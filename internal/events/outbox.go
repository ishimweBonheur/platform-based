package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	outboxBatchSize = 25
	outboxLease     = 30 * time.Second
	outboxInterval  = time.Second
)

type OutboxDispatcher struct {
	pool   *pgxpool.Pool
	writer *Writer
	logger *slog.Logger
}

type outboxRecord struct {
	id            string
	aggregateType string
	aggregateID   string
	eventType     EventType
	payload       json.RawMessage
	occurredAt    time.Time
}

func NewOutboxDispatcher(pool *pgxpool.Pool, writer *Writer, logger *slog.Logger) *OutboxDispatcher {
	return &OutboxDispatcher{pool: pool, writer: writer, logger: logger}
}

func (d *OutboxDispatcher) Run(ctx context.Context) {
	ticker := time.NewTicker(outboxInterval)
	defer ticker.Stop()
	for {
		if err := d.dispatch(ctx); err != nil && ctx.Err() == nil {
			d.logger.Error("outbox dispatch failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (d *OutboxDispatcher) dispatch(ctx context.Context) error {
	records, err := d.claim(ctx)
	if err != nil {
		return err
	}

	var failures []error
	for _, record := range records {
		publishCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := d.writer.Publish(publishCtx, Event{
			ID:            record.id,
			Type:          record.eventType,
			AggregateType: record.aggregateType,
			AggregateID:   record.aggregateID,
			OccurredAt:    record.occurredAt,
			Payload:       record.payload,
		})
		cancel()
		if err != nil {
			if releaseErr := d.release(ctx, record.id, err); releaseErr != nil {
				failures = append(failures, fmt.Errorf("release outbox event %s: %w", record.id, releaseErr))
			}
			failures = append(failures, fmt.Errorf("publish outbox event %s: %w", record.id, err))
			continue
		}
		if err := d.markPublished(ctx, record.id); err != nil {
			failures = append(failures, fmt.Errorf("mark outbox event %s published: %w", record.id, err))
		}
	}
	return errors.Join(failures...)
}

func (d *OutboxDispatcher) claim(ctx context.Context) ([]outboxRecord, error) {
	claimCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := d.pool.Begin(claimCtx)
	if err != nil {
		return nil, fmt.Errorf("begin outbox claim: %w", err)
	}
	defer tx.Rollback(claimCtx)

	rows, err := tx.Query(claimCtx, `
		WITH pending AS (
			SELECT id
			FROM outbox_events
			WHERE published_at IS NULL
			  AND (locked_until IS NULL OR locked_until < now())
			ORDER BY occurred_at, id
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE outbox_events AS event
		SET locked_until = now() + $2::interval,
		    attempts = event.attempts + 1
		FROM pending
		WHERE event.id = pending.id
		RETURNING event.id::text, event.aggregate_type, event.aggregate_id::text,
		          event.event_type, event.payload::text, event.occurred_at
	`, outboxBatchSize, outboxLease.String())
	if err != nil {
		return nil, fmt.Errorf("claim pending outbox events: %w", err)
	}

	records := make([]outboxRecord, 0, outboxBatchSize)
	for rows.Next() {
		var record outboxRecord
		var payload string
		if err := rows.Scan(
			&record.id,
			&record.aggregateType,
			&record.aggregateID,
			&record.eventType,
			&payload,
			&record.occurredAt,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read claimed outbox event: %w", err)
		}
		record.payload = json.RawMessage(payload)
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate claimed outbox events: %w", err)
	}
	rows.Close()
	if err := tx.Commit(claimCtx); err != nil {
		return nil, fmt.Errorf("commit outbox claim: %w", err)
	}
	return records, nil
}

func (d *OutboxDispatcher) markPublished(ctx context.Context, id string) error {
	updateCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := d.pool.Exec(updateCtx, `
		UPDATE outbox_events
		SET published_at = now(), locked_until = NULL, last_error = NULL
		WHERE id = $1 AND published_at IS NULL
	`, id)
	return err
}

func (d *OutboxDispatcher) release(ctx context.Context, id string, publishErr error) error {
	updateCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	message := []rune(publishErr.Error())
	if len(message) > 1000 {
		message = message[:1000]
	}
	_, err := d.pool.Exec(updateCtx, `
		UPDATE outbox_events
		SET locked_until = NULL, last_error = $2
		WHERE id = $1 AND published_at IS NULL
	`, id, string(message))
	return err
}
