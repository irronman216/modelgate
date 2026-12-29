package events

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestWebhookNotifierCooldown(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := NewWebhookNotifier(srv.URL, time.Minute)
	n.Notify(context.Background(), "budget_exceeded", "Key 1 reached daily cap")
	n.Notify(context.Background(), "budget_exceeded", "Key 1 reached daily cap again")

	if hits.Load() != 1 {
		t.Fatalf("expected cooldown to suppress duplicate alert, got %d hits", hits.Load())
	}
}
