package events

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// AlertNotifier sends budget or error spike notifications to a webhook (Slack/Discord).
type AlertNotifier interface {
	Notify(ctx context.Context, alertType, message string)
}

// WebhookNotifier posts JSON payloads to a Slack/Discord-compatible webhook URL with per-type cooldown.
type WebhookNotifier struct {
	webhookURL string
	cooldown   time.Duration
	httpClient *http.Client
	mu         sync.Mutex
	lastSent   map[string]time.Time
}

// NewWebhookNotifier creates a WebhookNotifier with a cooldown to prevent alert storms.
func NewWebhookNotifier(webhookURL string, cooldown time.Duration) *WebhookNotifier {
	if cooldown <= 0 {
		cooldown = 1 * time.Minute
	}
	return &WebhookNotifier{
		webhookURL: webhookURL,
		cooldown:   cooldown,
		httpClient: &http.Client{Timeout: 5 * time.Second},
		lastSent:   make(map[string]time.Time),
	}
}

// Notify sends a webhook alert if the cooldown for alertType has elapsed.
func (n *WebhookNotifier) Notify(ctx context.Context, alertType, message string) {
	if n.webhookURL == "" {
		return
	}

	n.mu.Lock()
	if prev, ok := n.lastSent[alertType]; ok && time.Since(prev) < n.cooldown {
		n.mu.Unlock()
		return
	}
	n.lastSent[alertType] = time.Now()
	n.mu.Unlock()

	payload, err := json.Marshal(map[string]string{
		"text":    "[ModelGate " + alertType + "] " + message,
		"content": "[ModelGate " + alertType + "] " + message,
	})
	if err != nil {
		return
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.webhookURL, bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.httpClient.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}
