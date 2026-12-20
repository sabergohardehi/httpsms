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
	ID                uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	EventType         string     `gorm:"column:event_type"`
	AggregateID       uuid.UUID  `gorm:"column:aggregate_id;type:uuid"`
	PayloadCiphertext []byte     `gorm:"column:payload_ciphertext"`
	PayloadKeyVersion string     `gorm:"column:payload_key_version"`
	Status            string     `gorm:"column:status"`
	Attempts          int        `gorm:"column:attempts"`
	AvailableAt       time.Time  `gorm:"column:available_at"`
	LeaseOwner        *string    `gorm:"column:lease_owner"`
	LeaseUntil        *time.Time `gorm:"column:lease_until"`
	LastErrorCode     *string    `gorm:"column:last_error_code"`
	CreatedAt         time.Time  `gorm:"column:created_at"`
	UpdatedAt         time.Time  `gorm:"column:updated_at"`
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
		*result = IdempotentMessageStoreResult{}
		insert := tx.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "user_id"}, {Name: "key_hash"}}, 
				DoNothing: true,
			}).
			Create(&record)
		if insert.Error != nil {
			return fmt.Errorf("insert idempotency record: %w", insert.Error)
		}

		if insert.RowsAffected == 0 {
			var existing GatewayIdempotencyRecord
			if err := tx.WithContext(ctx).
				Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("user_id = ? AND key_hash = ?", record.UserID, record.KeyHash).
				First(&existing).Error; err != nil {
				return fmt.Errorf("load conflicting idempotency record: %w", err)
			}
			if existing.ExpiresAt.After(time.Now().UTC()) {
				result.Created = false
				result.Record = existing
				return nil
			}

			// Expired keys may be reused. Replace the old record while holding
			// its row lock, then create the new Message and Outbox row atomically.
			if err := tx.WithContext(ctx).Model(&GatewayIdempotencyRecord{}).
				Where("id = ?", existing.ID).
				Updates(map[string]interface{}{
					"id":           record.ID,
					"request_hash": record.RequestHash,
					"hash_version": record.HashVersion,
					"message_id":   record.MessageID,
					"created_at":   record.CreatedAt,
					"expires_at":   record.ExpiresAt,
				}).Error; err != nil {
				return fmt.Errorf("replace expired idempotency record: %w", err)
			}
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

const (
	GatewayOutboxStatusPending    = "pending"
	GatewayOutboxStatusProcessing = "processing"
	GatewayOutboxStatusEnqueued   = "enqueued"
)

// Find returns an unexpired idempotency record for a user/key digest.
func (repository *GormGatewayIdempotencyRepository) Find(
	ctx context.Context,
	userID entities.UserID,
	keyHash string,
	now time.Time,
) (*GatewayIdempotencyRecord, error) {
	var record GatewayIdempotencyRecord
	err := repository.db.WithContext(ctx).
		Where("user_id = ? AND key_hash = ? AND expires_at > ?", userID, keyHash, now).
		First(&record).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find idempotency record: %w", err)
	}
	return &record, nil
}

// ClaimOutboxEvents atomically leases available or abandoned events to one
// worker. Expired processing leases are recoverable after a worker crash.
func (repository *GormGatewayIdempotencyRepository) ClaimOutboxEvents(
	ctx context.Context,
	workerID string,
	now time.Time,
	lease time.Duration,
	limit int,
) ([]GatewayOutboxEvent, error) {
	if workerID == "" || lease <= 0 || limit <= 0 {
		return nil, fmt.Errorf("outbox worker ID, positive lease, and positive batch limit are required")
	}

	claimed := make([]GatewayOutboxEvent, 0, limit)
	err := crdbgorm.ExecuteTx(ctx, repository.db, nil, func(tx *gorm.DB) error {
		claimed = claimed[:0]
		var events []GatewayOutboxEvent
		err := tx.WithContext(ctx).
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("available_at <= ?", now).
			Where("(status = ? OR (status = ? AND lease_until <= ?))",
				GatewayOutboxStatusPending, GatewayOutboxStatusProcessing, now).
			Order("available_at ASC, created_at ASC").
			Limit(limit).
			Find(&events).Error
		if err != nil {
			return fmt.Errorf("select outbox events: %w", err)
		}

		for i := range events {
			event := &events[i]
			result := tx.WithContext(ctx).Model(&GatewayOutboxEvent{}).
				Where("id = ?", event.ID).
				Updates(map[string]interface{}{
					"status":      GatewayOutboxStatusProcessing,
					"attempts":    gorm.Expr("attempts + 1"),
					"lease_owner": workerID,
					"lease_until": now.Add(lease),
					"updated_at":  now,
				})
			if result.Error != nil {
				return fmt.Errorf("lease outbox event: %w", result.Error)
			}
			if result.RowsAffected != 1 {
				return fmt.Errorf("outbox event lease lost for %s", event.ID)
			}
			event.Status = GatewayOutboxStatusProcessing
			event.Attempts++
			event.LeaseOwner = &workerID
			leaseUntil := now.Add(lease)
			event.LeaseUntil = &leaseUntil
			event.UpdatedAt = now
			claimed = append(claimed, *event)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("claim outbox events: %w", err)
	}
	return claimed, nil
}

// MarkOutboxEnqueued marks an event enqueued only for the worker holding its lease.
func (repository *GormGatewayIdempotencyRepository) MarkOutboxEnqueued(
	ctx context.Context,
	eventID uuid.UUID,
	workerID string,
	now time.Time,
) error {
	result := repository.db.WithContext(ctx).Model(&GatewayOutboxEvent{}).
		Where("id = ? AND status = ? AND lease_owner = ?", eventID, GatewayOutboxStatusProcessing, workerID).
		Updates(map[string]interface{}{
			"status":          GatewayOutboxStatusEnqueued,
			"lease_owner":     nil,
			"lease_until":     nil,
			"last_error_code": nil,
			"updated_at": now,
		})
	if result.Error != nil {
		return fmt.Errorf("mark outbox event enqueued: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("outbox delivery lease no longer owned for event %s", eventID)
	}
	return nil
}

// RetryOutboxEvent releases a lease and schedules a retry using a safe,
// bounded error code. Raw payloads and error messages must not be persisted.
func (repository *GormGatewayIdempotencyRepository) RetryOutboxEvent(
	ctx context.Context,
	eventID uuid.UUID,
	workerID string,
	nextAttempt time.Time,
	errorCode string,
) error {
	result := repository.db.WithContext(ctx).Model(&GatewayOutboxEvent{}).
		Where("id = ? AND status = ? AND lease_owner = ?", eventID, GatewayOutboxStatusProcessing, workerID).
		Updates(map[string]interface{}{
			"status":          GatewayOutboxStatusPending,
			"available_at":    nextAttempt,
			"lease_owner": nil,
			"lease_until": nil,
			"last_error_code": errorCode,
			"updated_at": time.Now().UTC(),
		})
	if result.Error != nil {
		return fmt.Errorf("schedule outbox retry: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("outbox retry lease no longer owned for event %s", eventID)
	}
	return nil
}

// PurgeExpiredIdempotencyRecords removes records whose retry-protection window
// has elapsed. Message history is retained independently.
func (repository *GormGatewayIdempotencyRepository) PurgeExpiredIdempotencyRecords(ctx context.Context, now time.Time) error {
	if err := repository.db.WithContext(ctx).
		Where("expires_at <= ?", now).
		Delete(&GatewayIdempotencyRecord{}).Error; err != nil {
		return fmt.Errorf("purge expired idempotency records: %w", err)
	}
	return nil
}

// PurgeEnqueuedOutboxEvents removes encrypted event snapshots after the
// configured retention period once Cloud Tasks has accepted the task.
func (repository *GormGatewayIdempotencyRepository) PurgeEnqueuedOutboxEvents(ctx context.Context, before time.Time) error {
	if err := repository.db.WithContext(ctx).
		Where("status = ? AND updated_at <= ?", GatewayOutboxStatusEnqueued, before).
		Delete(&GatewayOutboxEvent{}).Error; err != nil {
		return fmt.Errorf("purge enqueued outbox events: %w", err)
	}
	return nil
}
