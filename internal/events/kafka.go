package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/segmentio/kafka-go"
)

const Topic = "secureauth.events"

type EventType string

const (
	UserRegistered      EventType = "user.registered"
	UserEmailVerified   EventType = "user.email_verified"
	UserLogin           EventType = "user.login"
	UserLogout          EventType = "user.logout"
	UserPasswordReset   EventType = "user.password_reset"
	UserMFAEnabled      EventType = "user.mfa_enabled"
	UserSessionRevoked  EventType = "user.session_revoked"
	SecurityLoginFailed EventType = "security.login_failed"
)

type Event struct {
	ID            string          `json:"id"`
	Type          EventType       `json:"type"`
	AggregateType string          `json:"aggregate_type"`
	AggregateID   string          `json:"aggregate_id"`
	OccurredAt    time.Time       `json:"occurred_at"`
	Payload       json.RawMessage `json:"payload"`
}

type Writer struct {
	writer *kafka.Writer
}

func NewWriter(brokers []string) *Writer {
	return &Writer{
		writer: &kafka.Writer{
			Addr:         kafka.TCP(brokers...),
			Topic:        Topic,
			Balancer:     &kafka.LeastBytes{},
			RequiredAcks: kafka.RequireOne,
			Async:        false,
			BatchTimeout: 10 * time.Millisecond,
		},
	}
}

func (w *Writer) Publish(ctx context.Context, event Event) error {
	if !validEventType(event.Type) {
		return fmt.Errorf("unsupported event type %q", event.Type)
	}
	if event.ID == "" || event.AggregateType == "" || event.AggregateID == "" || !json.Valid(event.Payload) {
		return errors.New("event requires an id, aggregate type, aggregate id, and valid JSON payload")
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now().UTC()
	}
	value, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}
	return w.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(event.AggregateID),
		Value: value,
		Time:  event.OccurredAt,
		Headers: []kafka.Header{
			{Key: "event-type", Value: []byte(event.Type)},
			{Key: "event-id", Value: []byte(event.ID)},
		},
	})
}

func (w *Writer) Close() error {
	return w.writer.Close()
}

func InsertOutboxEvent(ctx context.Context, tx pgx.Tx, aggregateType, aggregateID string, eventType EventType, payload json.RawMessage) error {
	if !validEventType(eventType) {
		return fmt.Errorf("unsupported event type %q", eventType)
	}
	if aggregateType == "" || aggregateID == "" || !json.Valid(payload) {
		return errors.New("outbox event requires an aggregate type, aggregate id, and valid JSON payload")
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload)
		VALUES ($1, $2, $3, $4)
	`, aggregateType, aggregateID, string(eventType), payload)
	if err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

func Check(ctx context.Context, brokers []string) error {
	var failures []error
	for _, broker := range brokers {
		conn, err := kafka.DialContext(ctx, "tcp", broker)
		if err == nil {
			if deadline, ok := ctx.Deadline(); ok {
				err = conn.SetDeadline(deadline)
			}
		}
		if err == nil {
			_, err = conn.Brokers()
		}
		if conn != nil {
			_ = conn.Close()
		}
		if err == nil {
			return nil
		}
		failures = append(failures, fmt.Errorf("%s: %w", broker, err))
	}
	return errors.Join(failures...)
}

func validEventType(eventType EventType) bool {
	switch eventType {
	case UserRegistered, UserEmailVerified, UserLogin, UserLogout,
		UserPasswordReset, UserMFAEnabled, UserSessionRevoked, SecurityLoginFailed:
		return true
	default:
		return false
	}
}
