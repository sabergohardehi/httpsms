package repositories

import (
	"context"
	"fmt"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/cockroachdb/cockroach-go/v2/crdb/crdbgorm"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GatewayIdempotencyRecord stores a digest-only idempotency key and its
// canonical request digest. The raw client key must never reach this model.
type GatewayIdempotencyRecord struct {
	ID          uuid.UUID       `gorm:"column:id;type:uuid;primaryKey"`
	UserID      entities.UserID `gorm:"column:user_id"`
	KeyHash     string          `gorm:"column:key_hash"`
	RequestHash string          `gorm:"column:request_hash"`
	HashVersion int16           `gorm:"column:hash_version"`
	MessageID   uuid.UUID       `gorm:"column:message_id;type:uuid"`
	CreatedAt   time.Time       `gorm:"column:created_at"`
	ExpiresAt   time.Time       `gorm:"column:expires_at"`
}

func (GatewayIdempotencyRecord) TableName() string { return "gateway_idempotency_records" }

// GatewayOutboxEvent stores an encrypted CloudEvent snapshot. PayloadCiphertext
// must already be AEAD-encrypted and bound to ID before this row is persisted.
type GatewayOutboxEvent struct {
	ID                uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	EventType         string    `gorm:"column:event_type"`
	AggregateID       uuid.UUID `gorm:"column:aggregate_id;type:uuid"`
	PayloadCiphertext []byte    `gorm:"column:payload_ciphertext"`
	PayloadKeyVersion string    `gorm:"column:payload_key_version"`
	Status            string    `gorm:"column:status"`
	Attempts          int       `gorm:"column:attempts"`
	AvailableAt       time.Time `gorm:"column:available_at"`
	CreatedAt         time.Time `gorm:"column:created_at"`
	UpdatedAt         time.Time `gorm:"column:updated_at"`
}

func (GatewayOutboxEvent) TableName() string { return "gateway_outbox_events" }

// IdempotentMessageStoreResult distinguishes a newly committed message from
// an already-existing key. Existing record fields are returned for comparison.
type IdempotentMessageStoreResult struct {
	Created bool
	Record  GatewayIdempotencyRecord
}

// GormGatewayIdempotencyRepository commits Message + idempotency record +
// encrypted outbox event in one CockroachDB-retried transaction.
type GormGatewayIdempotencyRepository struct {
	db *gorm.DB
}

func NewGormGatewayIdempotencyRepository(db *gorm.DB) *GormGatewayIdempotencyRepository {
	return &GormGatewayIdempotencyRepository{db: db}
}

func (repository *GormGatewayIdempotencyRepository) Store(
	ctx context.Context,
	message *entities.Message,
	record GatewayIdempotencyRecord,
	event GatewayOutboxEvent,
) (*IdempotentMessageStoreResult, error) {
	if repository == nil || repository.db == nil {
		return nil, fmt.Errorf("gateway idempotency repository database is nil")
	}
	if message == nil || message.ID == uuid.Nil {
		return nil, fmt.Errorf("gateway idempotency message and message ID are required")
	}
	if record.ID == uuid.Nil || record.UserID == "" || record.KeyHash == "" ||
		record.RequestHash == "" || record.HashVersion < 1 || record.MessageID != message.ID {
		return nil, fmt.Errorf("gateway idempotency record is incomplete or inconsistent")
	}
	if event.ID == uuid.Nil || event.AggregateID != message.ID || event.EventType == "" ||
		len(event.PayloadCiphertext) == 0 || event.PayloadKeyVersion == "" {
		return nil, fmt.Errorf("gateway outbox event is incomplete or inconsistent")
	}

	result := &IdempotentMessageStoreResult{}
	err := crdbgorm.ExecuteTx(ctx, repository.db, nil, func(tx *gorm.DB) error {
		insert := tx.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "user_id"}, {Name: "key_hash"}},
				DoNothing: true,
			}).
			Create(&record)
		if insert.Error != nil {
			return fmt.Errorf("insert idempotency record: %w", insert.Error)
		}

		if insert.RowsAffected == 0 {
			var existing GatewayIdempotencyRecord
			if err := tx.WithContext(ctx).
				Where("user_id = ? AND key_hash = ?", record.UserID, record.KeyHash).
				First(&existing).Error; err != nil {
				return fmt.Errorf("load conflicting idempotency record: %w", err)
			}
			result.Created = false
			result.Record = existing
			return nil
		}

		if err := tx.WithContext(ctx).Create(message).Error; err != nil {
			return fmt.Errorf("insert idempotent message: %w", err)
		}
		if err := tx.WithContext(ctx).Create(&event).Error; err != nil {
			return fmt.Errorf("insert outbox event: %w", err)
		}

		result.Created = true
		result.Record = record
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store idempotent message transaction: %w", err)
	}
	return result, nil
}
