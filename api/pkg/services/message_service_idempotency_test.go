package services

import (
	"testing"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/events"
)

func TestGetSendDelayHonorsScheduledTime(t *testing.T) {
	service := &MessageService{}
	scheduledAt := time.Now().UTC().Add(5 * time.Minute)

	delay := service.getSendDelay(nil, events.MessageAPISentPayload{}, MessageSendParams{
		SendAt: &scheduledAt,
	}, 0)

	if delay <= 0 || delay > 5*time.Minute {
		t.Fatalf("getSendDelay() = %s; expected a positive delay no greater than five minutes", delay)
	}
}
