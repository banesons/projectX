package core

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/google/uuid"
)

// NotificationEvent represents an instant alert sent to unit occupants and/or guard desks.
type NotificationEvent struct {
	EventID       uuid.UUID      `json:"event_id"`
	TenantID      uuid.UUID      `json:"tenant_id"`
	Type          string         `json:"type"`
	Title         string         `json:"title"`
	Body          string         `json:"body"`
	PassID        *uuid.UUID     `json:"pass_id,omitempty"`
	UnitID        *uuid.UUID     `json:"unit_id,omitempty"`
	SiteID        *uuid.UUID     `json:"site_id,omitempty"`
	TargetUserIDs []uuid.UUID    `json:"target_user_ids,omitempty"`
	BroadcastDesk bool           `json:"broadcast_desk,omitempty"`
	Payload       map[string]any `json:"payload,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
}

// Notifier delivers real-time or asynchronous notifications across pluggable channels.
type Notifier interface {
	Notify(ctx context.Context, evt NotificationEvent) error
}

// ExternalMessageAdapter defines a pluggable adapter contract for future WhatsApp/SMS delivery.
type ExternalMessageAdapter interface {
	Channel() string
	SendVisitorAlert(ctx context.Context, recipients []UnitRecipient, evt NotificationEvent) error
}

// NoopExternalMessageAdapter is a stub adapter ready to be replaced by WhatsApp/SMS providers.
type NoopExternalMessageAdapter struct {
	Name string
}

func (a NoopExternalMessageAdapter) Channel() string {
	if a.Name != "" {
		return a.Name
	}
	return "whatsapp_sms_stub"
}

func (a NoopExternalMessageAdapter) SendVisitorAlert(_ context.Context, _ []UnitRecipient, _ NotificationEvent) error {
	return nil
}

type sseSubscriber struct {
	userID      uuid.UUID
	includeDesk bool
	ch          chan NotificationEvent
}

// SSEHub is an in-process pub/sub hub for Server-Sent Events keyed by tenant_id.
type SSEHub struct {
	mu   sync.RWMutex
	subs map[uuid.UUID]map[uint64]*sseSubscriber
	seq  uint64
}

// NewSSEHub constructs an SSEHub.
func NewSSEHub() *SSEHub {
	return &SSEHub{
		subs: make(map[uuid.UUID]map[uint64]*sseSubscriber),
	}
}

// Subscribe registers a client stream for tenantID and returns the channel plus an unsubscribe cleanup func.
func (h *SSEHub) Subscribe(tenantID, userID uuid.UUID, includeDesk bool) (<-chan NotificationEvent, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq++
	id := h.seq
	if h.subs[tenantID] == nil {
		h.subs[tenantID] = make(map[uint64]*sseSubscriber)
	}
	ch := make(chan NotificationEvent, 32)
	h.subs[tenantID][id] = &sseSubscriber{
		userID:      userID,
		includeDesk: includeDesk,
		ch:          ch,
	}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if tenantSubs, ok := h.subs[tenantID]; ok {
			if sub, exists := tenantSubs[id]; exists {
				delete(tenantSubs, id)
				close(sub.ch)
			}
			if len(tenantSubs) == 0 {
				delete(h.subs, tenantID)
			}
		}
	}
}

// Notify publishes evt to matching tenant SSE subscribers without blocking.
func (h *SSEHub) Notify(_ context.Context, evt NotificationEvent) error {
	if evt.EventID == uuid.Nil {
		evt.EventID = uuid.New()
	}
	if evt.CreatedAt.IsZero() {
		evt.CreatedAt = time.Now().UTC()
	}

	h.mu.RLock()
	tenantSubs := h.subs[evt.TenantID]
	targets := make([]*sseSubscriber, 0, len(tenantSubs))
	for _, sub := range tenantSubs {
		matchesUser := len(evt.TargetUserIDs) > 0 && slices.Contains(evt.TargetUserIDs, sub.userID)
		matchesDesk := evt.BroadcastDesk && sub.includeDesk
		broadcastAll := len(evt.TargetUserIDs) == 0 && evt.BroadcastDesk
		if matchesUser || matchesDesk || broadcastAll {
			targets = append(targets, sub)
		}
	}
	h.mu.RUnlock()

	for _, sub := range targets {
		select {
		case sub.ch <- evt:
		default:
			// Drop if slow consumer buffer is full so request path stays non-blocking.
		}
	}
	return nil
}

// PushSubscriptionReader loads active Web Push subscriptions for target users.
type PushSubscriptionReader interface {
	ListActivePushSubscriptionsByUsers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID) ([]PushSubscription, error)
}

// WebPushNotifier sends VAPID-authenticated Web Push messages when keys are configured.
type WebPushNotifier struct {
	repo       PushSubscriptionReader
	publicKey  string
	privateKey string
	subject    string
	logger     *slog.Logger
}

// NewWebPushNotifier constructs a WebPushNotifier (gracefully no-ops when VAPID keys are empty).
func NewWebPushNotifier(repo PushSubscriptionReader, publicKey, privateKey, subject string, logger *slog.Logger) *WebPushNotifier {
	if subject == "" {
		subject = "mailto:admin@projectx.local"
	}
	return &WebPushNotifier{
		repo:       repo,
		publicKey:  publicKey,
		privateKey: privateKey,
		subject:    subject,
		logger:     logger,
	}
}

// PublicKey returns the configured VAPID public key (empty when unconfigured).
func (w *WebPushNotifier) PublicKey() string {
	if w == nil {
		return ""
	}
	return w.publicKey
}

// Enabled reports whether both VAPID keys are configured.
func (w *WebPushNotifier) Enabled() bool {
	return w != nil && w.publicKey != "" && w.privateKey != "" && w.repo != nil
}

// Notify delivers Web Push alerts to target users if VAPID is configured.
func (w *WebPushNotifier) Notify(ctx context.Context, evt NotificationEvent) error {
	_, _, err := w.SendToUsers(ctx, evt)
	return err
}

// SendToUsers delivers Web Push alerts to target users and returns sent/failed counts.
func (w *WebPushNotifier) SendToUsers(ctx context.Context, evt NotificationEvent) (int, int, error) {
	if !w.Enabled() || len(evt.TargetUserIDs) == 0 {
		return 0, 0, nil
	}
	subs, err := w.repo.ListActivePushSubscriptionsByUsers(ctx, evt.TenantID, evt.TargetUserIDs)
	if err != nil || len(subs) == 0 {
		return 0, 0, err
	}
	payloadBytes, err := json.Marshal(evt)
	if err != nil {
		return 0, 0, err
	}
	sent, failed := 0, 0
	for _, sub := range subs {
		wpSub := &webpush.Subscription{
			Endpoint: sub.Endpoint,
			Keys: webpush.Keys{
				P256dh: sub.P256dh,
				Auth:   sub.AuthKey,
			},
		}
		resp, sendErr := webpush.SendNotificationWithContext(ctx, payloadBytes, wpSub, &webpush.Options{
			Subscriber:      w.subject,
			VAPIDPublicKey:  w.publicKey,
			VAPIDPrivateKey: w.privateKey,
			TTL:             60,
		})
		if resp != nil {
			if resp.StatusCode >= 400 && sendErr == nil {
				failed++
			} else if sendErr == nil {
				sent++
			}
			_ = resp.Body.Close()
		} else if sendErr == nil {
			sent++
		}
		if sendErr != nil {
			failed++
			if w.logger != nil {
				w.logger.Warn("webpush send failed", "subscription_id", sub.SubscriptionID, "error", sendErr)
			}
		}
	}
	return sent, failed, nil
}

// CompositeNotifier fans out NotificationEvents to multiple pluggable Notifier backends.
type CompositeNotifier struct {
	channels []Notifier
}

// NewCompositeNotifier constructs a CompositeNotifier.
func NewCompositeNotifier(channels ...Notifier) *CompositeNotifier {
	var valid []Notifier
	for _, ch := range channels {
		if ch != nil {
			valid = append(valid, ch)
		}
	}
	return &CompositeNotifier{channels: valid}
}

// Notify dispatches evt to all configured channels.
func (c *CompositeNotifier) Notify(ctx context.Context, evt NotificationEvent) error {
	if c == nil {
		return nil
	}
	if evt.EventID == uuid.Nil {
		evt.EventID = uuid.New()
	}
	if evt.CreatedAt.IsZero() {
		evt.CreatedAt = time.Now().UTC()
	}
	var firstErr error
	for _, ch := range c.channels {
		if err := ch.Notify(ctx, evt); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
