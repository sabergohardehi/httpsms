package services

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/outbox"
	"github.com/NdoleStudio/httpsms/pkg/repositories"
	cloudevents "github.com/cloudevents/sdk-go/v2"
	"github.com/google/uuid"
)

// OutboxKeyProvider resolves a versioned 32-byte encryption key. Implementations
// must fail closed when a key version is unavailable.
type OutboxKeyProvider func(version string) ([]byte, error)

// OutboxWorker leases encrypted event snapshots and enqueues them using stable
// Cloud Tasks names. The database remains the source of truth for retries.
type OutboxWorker struct {
	repository  *repositories.GormGatewayIdempotencyRepository
	dispatcher  *EventDispatcher
	keyProvider OutboxKeyProvider
	workerID    string
	batchSize   int
	lease       time.Duration
	lastCleanup time.Time
}

func NewOutboxWorker(
	repository *repositories.GormGatewayIdempotencyRepository,
	dispatcher *EventDispatcher,
	keyProvider OutboxKeyProvider,
	workerID string,
) (*OutboxWorker, error) {
	if repository == nil || dispatcher == nil || keyProvider == nil || workerID == "" {
		return nil, fmt.Errorf("outbox worker dependencies and worker ID are required")
	}
	return &OutboxWorker{
		repository:  repository,
		dispatcher:  dispatcher,
		keyProvider: keyProvider,
		workerID:    workerID,
		batchSize:   20,
		lease:       2 * time.Minute,
	}, nil
}

// RunOnce processes at most one batch. Failed work is returned to the database
// with bounded exponential backoff; the next process invocation can recover it.
func (worker *OutboxWorker) RunOnce(ctx context.Context) (int, error) {
	now := time.Now().UTC()
	if worker.lastCleanup.IsZero() || now.Sub(worker.lastCleanup) >= time.Hour {
		if err := worker.repository.PurgeExpiredIdempotencyRecords(ctx, now); err != nil {
			return 0, err
		}
		if err := worker.repository.PurgeEnqueuedOutboxEvents(ctx, now.Add(-24*time.Hour)); err != nil {
			return 0, err
		}
		worker.lastCleanup = now
	}
	events, err := worker.repository.ClaimOutboxEvents(ctx, worker.workerID, now, worker.lease, worker.batchSize)
	if err != nil {
		return 0, err
	}

	processed := 0
	var firstErr error
	for _, item := range events {
		processed++
		if err := worker.dispatchOne(ctx, item); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return processed, firstErr
}

func (worker *OutboxWorker) dispatchOne(ctx context.Context, item repositories.GatewayOutboxEvent) error {
	key, err := worker.keyProvider(item.PayloadKeyVersion)
	if err != nil {
		return worker.retry(ctx, item, "encryption_key_unavailable", err)
	}

	plaintext, err := outbox.DecryptPayload(item.PayloadCiphertext, key, item.ID.String())
	if err != nil {
		return worker.retry(ctx, item, "payload_decryption_failed", err)
	}

	event := cloudevents.NewEvent()
	if err = json.Unmarshal(plaintext, &event); err != nil {
		return worker.retry(ctx, item, "event_decode_failed", err)
	}
	if err = event.Validate(); err != nil {
		return worker.retry(ctx, item, "event_validation_failed", err)
	}
	if event.ID() != item.ID.String() || event.Type() != item.EventType {
		return worker.retry(ctx, item, "event_identity_mismatch", fmt.Errorf("stored event identity mismatch"))
	}

	if _, err = worker.dispatcher.DispatchDurable(ctx, event); err != nil {
		return worker.retry(ctx, item, "queue_enqueue_failed", err)
	}

	if err = worker.repository.MarkOutboxEnqueued(ctx, item.ID, worker.workerID, time.Now().UTC()); err != nil {
		return fmt.Errorf("mark outbox event %s enqueued after Cloud Tasks accepted the task: %w", item.ID, err)
	}
	return nil
}

func (worker *OutboxWorker) retry(ctx context.Context, item repositories.GatewayOutboxEvent, code string, cause error) error {
	attempt := item.Attempts
	if attempt < 1 {
		attempt = 1
	}
	delaySeconds := math.Pow(2, float64(min(attempt, 8)))
	next := time.Now().UTC().Add(time.Duration(delaySeconds) * time.Second)
	if err := worker.repository.RetryOutboxEvent(ctx, item.ID, worker.workerID, next, code); err != nil {
		return fmt.Errorf("outbox event %s failed (%s): %v; retry scheduling failed: %w", item.ID, code, cause, err)
	}
	return fmt.Errorf("outbox event %s scheduled for retry (%s): %w", item.ID, code, cause)
}

// ParseOutboxEventID validates a CloudEvent ID before persisting it in the
// UUID-keyed outbox schema.
func ParseOutboxEventID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("CloudEvent ID must be a UUID for outbox persistence: %w", err)
	}
	return parsed, nil
}
