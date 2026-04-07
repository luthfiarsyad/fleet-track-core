package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/luthfiarsyad/fleet-track-core/internal/domain"
)

// -- RabbitMQ publisher -------------------------------------------------------

type rabbitPublisher struct {
	conn     *amqp.Connection
	ch       *amqp.Channel
	exchange string
	log      *slog.Logger
}

// NewRabbitMQPublisher dials RabbitMQ, opens a channel, and declares a
// durable topic exchange. Implements domain.AlertPublisher.
func NewRabbitMQPublisher(amqpURL, exchange string, log *slog.Logger) (domain.AlertPublisher, error) {
	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		return nil, fmt.Errorf("queue: dial: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("queue: open channel: %w", err)
	}

	// topic exchange — consumers bind with patterns like "geofence.#" or "geofence.V1"
	if err := ch.ExchangeDeclare(
		exchange,
		"topic",
		true,  // durable: survives broker restart
		false, // auto-delete
		false, // internal
		false, // no-wait
		nil,
	); err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("queue: declare exchange %q: %w", exchange, err)
	}

	log.Info("rabbitmq publisher ready", "exchange", exchange)
	return &rabbitPublisher{conn: conn, ch: ch, exchange: exchange, log: log}, nil
}

// Publish serialises alert to JSON and routes it as "geofence.<vehicle_id>".
func (p *rabbitPublisher) Publish(ctx context.Context, alert domain.GeofenceAlert) error {
	body, err := json.Marshal(alert)
	if err != nil {
		return fmt.Errorf("queue: marshal: %w", err)
	}

	routingKey := "geofence." + alert.VehicleID
	if err := p.ch.PublishWithContext(ctx,
		p.exchange,
		routingKey,
		false, // mandatory
		false, // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent, // survives broker restart
			Body:         body,
		},
	); err != nil {
		return fmt.Errorf("queue: publish to %q: %w", routingKey, err)
	}

	p.log.Info("geofence alert published", "routing_key", routingKey)
	return nil
}

func (p *rabbitPublisher) Close() error {
	if err := p.ch.Close(); err != nil {
		return fmt.Errorf("queue: close channel: %w", err)
	}
	return p.conn.Close()
}

// -- No-op publisher ----------------------------------------------------------
// Used by cmd/api which has no need to publish alerts; avoids nil guards.

type noopPublisher struct{}

// NewNoopPublisher returns a domain.AlertPublisher that discards all alerts.
func NewNoopPublisher() domain.AlertPublisher { return &noopPublisher{} }

func (*noopPublisher) Publish(_ context.Context, _ domain.GeofenceAlert) error { return nil }
func (*noopPublisher) Close() error                                             { return nil }
