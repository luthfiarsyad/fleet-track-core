package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// AlertPayload is the JSON message published to the geofence_alerts exchange.
type AlertPayload struct {
	VehicleID string    `json:"vehicle_id"`
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	Timestamp time.Time `json:"timestamp"`
	Event     string    `json:"event"`
}

// Publisher manages an AMQP connection and channel for publishing geofence alerts.
type Publisher struct {
	conn     *amqp.Connection
	ch       *amqp.Channel
	exchange string
	logger   *slog.Logger
}

// NewPublisher dials RabbitMQ, opens a channel, and declares the exchange.
func NewPublisher(amqpURL, exchange string, logger *slog.Logger) (*Publisher, error) {
	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to RabbitMQ: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to open AMQP channel: %w", err)
	}

	// Declare a durable topic exchange so messages survive broker restarts.
	// Consumers (e.g. notification service) bind their own queues to this exchange.
	err = ch.ExchangeDeclare(
		exchange, // name
		"topic",  // kind  — "topic" allows routing by vehicle_id.# patterns
		true,     // durable
		false,    // auto-deleted
		false,    // internal
		false,    // no-wait
		nil,      // args
	)
	if err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("failed to declare exchange %q: %w", exchange, err)
	}

	logger.Info("RabbitMQ publisher ready", "exchange", exchange)

	return &Publisher{
		conn:     conn,
		ch:       ch,
		exchange: exchange,
		logger:   logger,
	}, nil
}

// PublishAlert serialises payload and publishes it to the geofence exchange.
// The routing key is "geofence.<vehicle_id>" so consumers can filter per vehicle.
func (p *Publisher) PublishAlert(ctx context.Context, payload AlertPayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal alert payload: %w", err)
	}

	routingKey := fmt.Sprintf("geofence.%s", payload.VehicleID)

	err = p.ch.PublishWithContext(ctx,
		p.exchange, // exchange
		routingKey, // routing key
		false,      // mandatory
		false,      // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent, // survive broker restart
			Timestamp:    time.Now(),
			Body:         body,
		},
	)
	if err != nil {
		return fmt.Errorf("failed to publish alert for vehicle %q: %w", payload.VehicleID, err)
	}

	p.logger.Info("geofence alert published",
		"exchange", p.exchange,
		"routing_key", routingKey,
		"vehicle_id", payload.VehicleID,
	)
	return nil
}

// Close cleanly shuts down the channel and connection.
func (p *Publisher) Close() {
	p.logger.Info("closing RabbitMQ publisher")
	if p.ch != nil {
		p.ch.Close()
	}
	if p.conn != nil {
		p.conn.Close()
	}
}
