package mqtt

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	pahomqtt "github.com/eclipse/paho.mqtt.golang"

	"github.com/fleet-track-bs/telemetry-service/internal/db"
	"github.com/fleet-track-bs/telemetry-service/internal/geofence"
)

// locationPayload mirrors the JSON structure published by vehicle clients.
// Example: {"id": "V1", "lat": -6.17, "lng": 106.82, "ts": 1672531200}
type locationPayload struct {
	ID  string  `json:"id"`
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
	Ts  int64   `json:"ts"`
}

// Subscriber manages an MQTT client that listens for vehicle location messages.
type Subscriber struct {
	client  pahomqtt.Client
	store   *db.Store
	checker *geofence.Checker
	logger  *slog.Logger
}

// NewSubscriber creates and connects a new MQTT subscriber.
func NewSubscriber(
	brokerURL, clientID string,
	store *db.Store,
	checker *geofence.Checker,
	logger *slog.Logger,
) (*Subscriber, error) {
	opts := pahomqtt.NewClientOptions().
		AddBroker(brokerURL).
		SetClientID(clientID).
		SetCleanSession(true).
		SetAutoReconnect(true).
		SetConnectTimeout(10 * time.Second).
		SetWriteTimeout(10 * time.Second).
		SetOnConnectHandler(func(c pahomqtt.Client) {
			logger.Info("connected to MQTT broker", "broker", brokerURL)
		}).
		SetConnectionLostHandler(func(c pahomqtt.Client, err error) {
			logger.Warn("lost MQTT connection, reconnecting...", "err", err)
		})

	client := pahomqtt.NewClient(opts)

	if token := client.Connect(); token.Wait() && token.Error() != nil {
		return nil, fmt.Errorf("failed to connect to MQTT broker: %w", token.Error())
	}

	return &Subscriber{
		client:  client,
		store:   store,
		checker: checker,
		logger:  logger,
	}, nil
}

// Subscribe starts listening on the given topic.
func (s *Subscriber) Subscribe(topic string, qos byte) error {
	token := s.client.Subscribe(topic, qos, s.handleMessage)
	if token.Wait() && token.Error() != nil {
		return fmt.Errorf("failed to subscribe to topic %q: %w", topic, token.Error())
	}
	s.logger.Info("subscribed to MQTT topic", "topic", topic, "qos", qos)
	return nil
}

// Disconnect gracefully unsubscribes and closes the MQTT connection.
func (s *Subscriber) Disconnect() {
	s.logger.Info("disconnecting MQTT client")
	s.client.Disconnect(500) // wait up to 500ms for in-flight messages
}

// handleMessage is the MQTT MessageHandler callback invoked for each message.
func (s *Subscriber) handleMessage(_ pahomqtt.Client, msg pahomqtt.Message) {
	s.logger.Debug("received MQTT message", "topic", msg.Topic())

	var payload locationPayload
	if err := json.Unmarshal(msg.Payload(), &payload); err != nil {
		s.logger.Error("failed to parse location payload",
			"topic", msg.Topic(),
			"payload", string(msg.Payload()),
			"err", err,
		)
		return
	}

	loc := db.VehicleLocation{
		VehicleID: payload.ID,
		Lat:       payload.Lat,
		Lng:       payload.Lng,
		Timestamp: time.Unix(payload.Ts, 0).UTC(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Persist location to PostgreSQL
	if err := s.store.InsertLocation(ctx, loc); err != nil {
		s.logger.Error("failed to persist vehicle location",
			"vehicle_id", loc.VehicleID,
			"err", err,
		)
		return
	}

	s.logger.Info("vehicle location persisted",
		"vehicle_id", loc.VehicleID,
		"lat", loc.Lat,
		"lng", loc.Lng,
		"ts", loc.Timestamp,
	)

	// 2. Check geofence — publishes RabbitMQ alert if within radius
	s.checker.Check(context.Background(), loc)
}
