//go:build integration

package repositories

import (
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/migrations"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func newGatewayIntegrationDB(t *testing.T) (*gorm.DB, *GormGatewayIdempotencyRepository) {
	t.Helper()
	dsn := os.Getenv("TEST_HEARTBEAT_SQL_DSN")
	require.NotEmpty(t, dsn, "TEST_HEARTBEAT_SQL_DSN is required")

	admin, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true})
	require.NoError(t, err)
	adminSQL, err := admin.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, adminSQL.Close()) })

	name := "gateway_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	require.NoError(t, admin.Exec("CREATE DATABASE "+name).Error)

	parsed, err := url.Parse(dsn)
	require.NoError(t, err)
	parsed.Path = "/" + name
	db, err := gorm.Open(postgres.Open(parsed.String()), &gorm.Config{TranslateError: true})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, sqlDB.Close())
		require.NoError(t, admin.Exec("DROP DATABASE IF EXISTS "+name+" CASCADE").Error)
	})

	require.NoError(t, db.AutoMigrate(&entities.Message{}))
	require.NoError(t, migrations.Run(t.Context(), db))
	return db, NewGormGatewayIdempotencyRepository(db)
}

func gatewayStoreInput(userID entities.UserID, keyHash, requestHash string, messageID uuid.UUID, now time.Time) (*entities.Message, GatewayIdempotencyRecord, GatewayOutboxEvent) {
	message := &entities.Message{
		ID: messageID, Owner: "+18005550100", Contact: "+18005550101",
		UserID: userID, Content: "integration-test", Type: entities.MessageTypeMobileTerminated,
		Status: entities.MessageStatusPending, RequestReceivedAt: now,
		CreatedAt: now, UpdatedAt: now, OrderTimestamp: now, MaxSendAttempts: 1,
	}
	record := GatewayIdempotencyRecord{
		ID: uuid.New(), UserID: userID, KeyHash: keyHash, RequestHash: requestHash,
		HashVersion: 1, MessageID: messageID, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	event := GatewayOutboxEvent{
		ID: uuid.New(), EventType: "message.api.sent", AggregateID: messageID,
		PayloadCiphertext: []byte("encrypted-test-payload"), PayloadKeyVersion: "test-v1",
		Status: GatewayOutboxStatusPending, AvailableAt: now, CreatedAt: now, UpdatedAt: now,
	}
	return message, record, event
}

func TestGatewayIdempotencyConcurrentSameKeyCreatesOneMessageAndOutbox(t *testing.T) {
	db, repository := newGatewayIntegrationDB(t)
	ctx := t.Context()
	now := time.Now().UTC()
	userID := entities.UserID(uuid.NewString())
	const workers = 8

	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]*IdempotentMessageStoreResult, workers)
	errs := make([]error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			message, record, event := gatewayStoreInput(userID, strings.Repeat("a", 64), "same-request", uuid.New(), now)
			results[i], errs[i] = repository.Store(ctx, message, record, event)
		}(i)
	}
	close(start)
	wg.Wait()

	created := 0
	var canonicalMessageID uuid.UUID
	for i := range results {
		require.NoError(t, errs[i], "worker %d", i)
		require.NotNil(t, results[i])
		if results[i].Created {
			created++
		}
		if canonicalMessageID == uuid.Nil {
			canonicalMessageID = results[i].Record.MessageID
		}
		require.Equal(t, canonicalMessageID, results[i].Record.MessageID)
	}
	require.Equal(t, 1, created, "exactly one transaction must create the message")
	var messageCount, outboxCount int64
	require.NoError(t, db.Model(&entities.Message{}).Where("user_id = ?", userID).Count(&messageCount).Error)
	require.NoError(t, db.Model(&GatewayOutboxEvent{}).Where("aggregate_id = ?", canonicalMessageID).Count(&outboxCount).Error)
	require.EqualValues(t, 1, messageCount)
	require.EqualValues(t, 1, outboxCount)
}

func TestGatewayIdempotencyScopesKeysPerUserAndReplacesExpiredKey(t *testing.T) {
	_, repository := newGatewayIntegrationDB(t)
	ctx := t.Context()
	now := time.Now().UTC()
	keyHash := strings.Repeat("b", 64)

	firstUser, secondUser := entities.UserID(uuid.NewString()), entities.UserID(uuid.NewString())
	for _, userID := range []entities.UserID{firstUser, secondUser} {
		message, record, event := gatewayStoreInput(userID, keyHash, "request", uuid.New(), now)
		result, err := repository.Store(ctx, message, record, event)
		require.NoError(t, err)
		require.True(t, result.Created, "same key hash must be scoped by user")
	}

	expiredUser := entities.UserID(uuid.NewString())
	oldMessageID := uuid.New()
	oldMessage, oldRecord, oldEvent := gatewayStoreInput(expiredUser, keyHash, "old-request", oldMessageID, now)
	oldRecord.ExpiresAt = now.Add(-time.Minute)
	oldResult, err := repository.Store(ctx, oldMessage, oldRecord, oldEvent)
	require.NoError(t, err)
	require.True(t, oldResult.Created)

	newMessage, newRecord, newEvent := gatewayStoreInput(expiredUser, keyHash, "new-request", uuid.New(), now)
	newResult, err := repository.Store(ctx, newMessage, newRecord, newEvent)
	require.NoError(t, err)
	require.True(t, newResult.Created)
	require.Equal(t, newMessage.ID, newResult.Record.MessageID)

	saved, err := repository.Find(ctx, expiredUser, keyHash, now)
	require.NoError(t, err)
	require.NotNil(t, saved)
	require.Equal(t, newMessage.ID, saved.MessageID)
}

func TestGatewayIdempotencyTransactionRollsBackOnMessageInsertFailure(t *testing.T) {
	db, repository := newGatewayIntegrationDB(t)
	ctx := t.Context()
	now := time.Now().UTC()
	userID := entities.UserID(uuid.NewString())
	messageID := uuid.New()

	existing, _, _ := gatewayStoreInput(userID, strings.Repeat("c", 64), "existing", messageID, now)
	require.NoError(t, db.Create(existing).Error)

	message, record, event := gatewayStoreInput(userID, strings.Repeat("d", 64), "new-request", messageID, now)
	_, err := repository.Store(ctx, message, record, event)
	require.Error(t, err)

	saved, findErr := repository.Find(ctx, userID, record.KeyHash, now)
	require.NoError(t, findErr)
	require.Nil(t, saved)
	var outboxCount int64
	require.NoError(t, db.Model(&GatewayOutboxEvent{}).Where("id = ?", event.ID).Count(&outboxCount).Error)
	require.Zero(t, outboxCount)
}

func TestGatewayOutboxLeaseCanBeRecoveredAfterWorkerCrash(t *testing.T) {
	db, repository := newGatewayIntegrationDB(t)
	ctx := t.Context()
	now := time.Now().UTC()
	userID := entities.UserID(uuid.NewString())
	message, record, event := gatewayStoreInput(userID, strings.Repeat("e", 64), "request", uuid.New(), now)
	_, err := repository.Store(ctx, message, record, event)
	require.NoError(t, err)

	first, err := repository.ClaimOutboxEvents(ctx, "worker-a", now.Add(time.Second), time.Minute, 10)
	require.NoError(t, err)
	require.Len(t, first, 1)
	second, err := repository.ClaimOutboxEvents(ctx, "worker-b", now.Add(2*time.Minute), time.Minute, 10)
	require.NoError(t, err)
	require.Len(t, second, 1)
	require.Equal(t, event.ID, second[0].ID)

	require.Error(t, repository.MarkOutboxEnqueued(ctx, event.ID, "worker-a", now.Add(2*time.Minute)))
	require.NoError(t, repository.MarkOutboxEnqueued(ctx, event.ID, "worker-b", now.Add(2*time.Minute)))

	var saved GatewayOutboxEvent
	require.NoError(t, db.First(&saved, "id = ?", event.ID).Error)
	require.Equal(t, GatewayOutboxStatusEnqueued, saved.Status)
}

func TestGatewayMigrationsAreRepeatSafeAndRejectLedgerDrift(t *testing.T) {
	db, _ := newGatewayIntegrationDB(t)
	ctx := t.Context()
	require.NoError(t, migrations.Run(ctx, db))

	var ledger struct {
		Version  int64
		Name     string
		Checksum string
	}
	require.NoError(t, db.Table("gateway_schema_migrations").Where("version = ?", 1).Take(&ledger).Error)
	require.NotEmpty(t, ledger.Checksum)

	require.NoError(t, db.Table("gateway_schema_migrations").Where("version = ?", 1).Update("checksum", strings.Repeat("0", 64)).Error)
	require.Error(t, migrations.Run(ctx, db), "checksum drift must fail closed")
	require.NoError(t, db.Table("gateway_schema_migrations").Where("version = ?", 1).Update("checksum", ledger.Checksum).Error)
	require.NoError(t, migrations.Run(ctx, db))
	require.Equal(t, "gateway_idempotency_and_outbox", ledger.Name)
}

func TestGatewayIdempotencyDifferentRequestHashReturnsOriginalRecord(t *testing.T) {
	db, repository := newGatewayIntegrationDB(t)
	ctx := t.Context()
	now := time.Now().UTC()
	userID := entities.UserID(uuid.NewString())
	keyHash := strings.Repeat("f", 64)

	firstMessage, firstRecord, firstEvent := gatewayStoreInput(userID, keyHash, "request-one", uuid.New(), now)
	first, err := repository.Store(ctx, firstMessage, firstRecord, firstEvent)
	require.NoError(t, err)
	require.True(t, first.Created)

	secondMessage, secondRecord, secondEvent := gatewayStoreInput(userID, keyHash, "request-two", uuid.New(), now)
	second, err := repository.Store(ctx, secondMessage, secondRecord, secondEvent)
	require.NoError(t, err)
	require.False(t, second.Created)
	require.Equal(t, first.Record.MessageID, second.Record.MessageID)
	require.Equal(t, "request-one", second.Record.RequestHash)

	var messageCount, outboxCount int64
	require.NoError(t, db.Model(&entities.Message{}).Where("user_id = ?", userID).Count(&messageCount).Error)
	require.NoError(t, db.Model(&GatewayOutboxEvent{}).Where("aggregate_id IN ?", []uuid.UUID{firstMessage.ID, secondMessage.ID}).Count(&outboxCount).Error)
	require.EqualValues(t, 1, messageCount)
	require.EqualValues(t, 1, outboxCount)
}

func TestGatewayIdempotencyTransactionRollsBackMessageWhenOutboxInsertFails(t *testing.T) {
	db, repository := newGatewayIntegrationDB(t)
	ctx := t.Context()
	now := time.Now().UTC()
	userID := entities.UserID(uuid.NewString())
	eventID := uuid.New()

	existing := GatewayOutboxEvent{
		ID: eventID, EventType: "message.api.sent", AggregateID: uuid.New(),
		PayloadCiphertext: []byte("existing-ciphertext"), PayloadKeyVersion: "test-v1",
		Status: GatewayOutboxStatusPending, AvailableAt: now, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, db.Create(&existing).Error)

	message, record, event := gatewayStoreInput(userID, strings.Repeat("9", 64), "new-request", uuid.New(), now)
	event.ID = eventID
	_, err := repository.Store(ctx, message, record, event)
	require.Error(t, err)

	saved, findErr := repository.Find(ctx, userID, record.KeyHash, now)
	require.NoError(t, findErr)
	require.Nil(t, saved)

	var messageCount, outboxCount int64
	require.NoError(t, db.Model(&entities.Message{}).Where("id = ?", message.ID).Count(&messageCount).Error)
	require.NoError(t, db.Model(&GatewayOutboxEvent{}).Where("id = ?", eventID).Count(&outboxCount).Error)
	require.Zero(t, messageCount, "message insert must roll back with failed outbox insert")
	require.EqualValues(t, 1, outboxCount, "pre-existing outbox event must remain unchanged")
}
