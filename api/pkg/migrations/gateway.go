package migrations

import (
	"context"
	"fmt"
	"time"

	"github.com/cockroachdb/cockroach-go/v2/crdb/crdbgorm"
	"gorm.io/gorm"
)

type migration struct {
	version int64
	name    string
	statements []string
}

var gatewayMigrations = []migration{
	{
		version: 1,
		name: "gateway_idempotency_and_outbox",
		statements: []string{
			`CREATE TABLE IF NOT EXISTS gateway_idempotency_records (
				id UUID PRIMARY KEY,
				user_id VARCHAR(128) NOT NULL,
				key_hash CHAR(64) NOT NULL,
				request_hash CHAR(64) NOT NULL,
				hash_version SMALLINT NOT NULL,
				message_id UUID NOT NULL,
				created_at TIMESTAMPTZ NOT NULL,
				expires_at TIMESTAMPTZ NOT NULL,
				CONSTRAINT uq_gateway_idempotency_user_key UNIQUE (user_id, key_hash)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_gateway_idempotency_expires_at
				ON gateway_idempotency_records (expires_at)`,
			`CREATE TABLE IF NOT EXISTS gateway_outbox_events (
				id UUID PRIMARY KEY,
				event_type VARCHAR(160) NOT NULL,
				aggregate_id UUID NOT NULL,
				payload_ciphertext BYTEA NOT NULL,
				payload_key_version VARCHAR(64) NOT NULL,
				status VARCHAR(24) NOT NULL DEFAULT 'pending',
				attempts INTEGER NOT NULL DEFAULT 0,
				available_at TIMESTAMPTZ NOT NULL,
				lease_owner VARCHAR(128),
				lease_until TIMESTAMPTZ,
				last_error_code VARCHAR(96),
				created_at TIMESTAMPTZ NOT NULL,
				updated_at TIMESTAMPTZ NOT NULL
			)`,
			`CREATE INDEX IF NOT EXISTS idx_gateway_outbox_ready
				ON gateway_outbox_events (status, available_at)`,
			`CREATE INDEX IF NOT EXISTS idx_gateway_outbox_lease
				ON gateway_outbox_events (lease_until)`,
			`CREATE INDEX IF NOT EXISTS idx_gateway_outbox_aggregate
				ON gateway_outbox_events (aggregate_id, created_at)`,
		},
	},
}

// Run applies additive, versioned Gateway schema migrations. Each migration's
// DDL and ledger entry are committed together; failures stop startup.
func Run(ctx context.Context, db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("gateway migrations: database is nil")
	}

	if err := db.WithContext(ctx).Exec(`CREATE TABLE IF NOT EXISTS gateway_schema_migrations (
		version BIGINT PRIMARY KEY,
		name VARCHAR(160) NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL
	)`).Error; err != nil {
		return fmt.Errorf("gateway migrations: create ledger: %w", err)
	}

	for _, item := range gatewayMigrations {
		var count int64
		if err := db.WithContext(ctx).
			Table("gateway_schema_migrations").
			Where("version = ?", item.version).
			Count(&count).Error; err != nil {
			return fmt.Errorf("gateway migrations: check version %d: %w", item.version, err)
		}
		if count > 0 {
			continue
		}

		err := crdbgorm.ExecuteTx(ctx, db, nil, func(tx *gorm.DB) error {
			var applied int64
			if err := tx.Table("gateway_schema_migrations").
				Where("version = ?", item.version).
				Count(&applied).Error; err != nil {
				return err
			}
			if applied > 0 {
				return nil
			}

			for _, statement := range item.statements {
				if err := tx.Exec(statement).Error; err != nil {
					return fmt.Errorf("migration %d (%s): %w", item.version, item.name, err)
				}
			}

			return tx.Table("gateway_schema_migrations").Create(map[string]interface{}{
				"version": item.version,
				"name": item.name,
				"applied_at": time.Now().UTC(),
			}).Error
		})
		if err != nil {
			return fmt.Errorf("gateway migrations: apply version %d: %w", item.version, err)
		}
	}

	return nil
}
