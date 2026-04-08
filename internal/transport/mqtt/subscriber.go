// Package mqtt implements the MQTT transport layer using Eclipse Paho.
package mqtt

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"github.com/luthfiarsyad/fleet-track-core/internal/domain"
	"github.com/luthfiarsyad/fleet-track-core/internal/service"
)

// locationPayload is the expected JSON format from vehicle publishers.
// Example: {"id":"V1","lat":-6.17,"lng":106.82,"ts":1672531200}
type locationPayload struct {
	VehicleID string  `json:"vehicle_id"`
	Lat       float64 `json:"latitude"`
	Lng       float64 `json:"longitude"`
	Ts        int64   `json:"timestamp"` // Unix epoch seconds
}

// Subscriber manages a Paho MQTT client and routes incoming location messages
// to the service layer for ingestion.
type Subscriber struct {
	client paho.Client
	svc    service.LocationService
	topic  string
	log    *slog.Logger
}

// NewSubscriber creates and connects a Paho MQTT client.
// Auto-reconnect is enabled — the broker going down does not crash the process.
func NewSubscriber(brokerURL, clientID, topic string, svc service.LocationService, log *slog.Logger) (*Subscriber, error) {
	opts := paho.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID(clientID).
		SetCleanSession(true).
		SetAutoReconnect(true).
		SetConnectTimeout(10 * time.Second).
		SetOnConnectHandler(func(_ paho.Client) {
			log.Info("mqtt connected", "broker", brokerURL)
		}).
		SetConnectionLostHandler(func(_ paho.Client, err error) {
			log.Warn("mqtt connection lost — reconnecting", "err", err)
		})

	client := paho.NewClient(opts)
	if tok := client.Connect(); tok.Wait() && tok.Error() != nil {
		return nil, fmt.Errorf("mqtt: connect to %s: %w", brokerURL, tok.Error())
	}

	return &Subscriber{client: client, svc: svc, topic: topic, log: log}, nil
}

// Start subscribes to the configured MQTT topic and begins processing messages.
// qos=1 ensures at-least-once delivery without the overhead of QoS 2 handshakes.
func (s *Subscriber) Start(qos byte) error {
	tok := s.client.Subscribe(s.topic, qos, s.handleMessage)
	if tok.Wait() && tok.Error() != nil {
		return fmt.Errorf("mqtt: subscribe to %q: %w", s.topic, tok.Error())
	}
	s.log.Info("mqtt subscriber started", "topic", s.topic, "qos", qos)
	return nil
}

// Stop gracefully disconnects the MQTT client, waiting up to 500ms for
// in-flight message handlers to complete before disconnecting.
func (s *Subscriber) Stop() {
	s.client.Disconnect(500)
	s.log.Info("mqtt subscriber stopped")
}

// handleMessage is the Paho MessageHandler callback.
// It runs in a goroutine managed by the Paho library.
func (s *Subscriber) handleMessage(_ paho.Client, msg paho.Message) {
	var p locationPayload
	if err := json.Unmarshal(msg.Payload(), &p); err != nil {
		s.log.Error("mqtt: malformed payload",
			"topic", msg.Topic(),
			"payload", string(msg.Payload()),
			"err", err,
		)
		return
	}

	loc := domain.VehicleLocation{
		VehicleID: p.VehicleID,
		Lat:       p.Lat,
		Lng:       p.Lng,
		Timestamp: time.Unix(p.Ts, 0).UTC(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.svc.Ingest(ctx, loc); err != nil {
		s.log.Error("mqtt: ingest failed",
			"vehicle_id", loc.VehicleID,
			"err", err,
		)
	}
}
