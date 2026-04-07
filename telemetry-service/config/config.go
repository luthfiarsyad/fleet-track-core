package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds all configuration for the telemetry service.
type Config struct {
	// PostgreSQL
	DatabaseURL string

	// MQTT Broker
	MQTTBroker   string
	MQTTClientID string
	MQTTTopic    string
	MQTTQOS      byte

	// RabbitMQ
	RabbitMQURL      string
	GeofenceExchange string

	// Geofence target
	GeofenceTargetLat float64
	GeofenceTargetLng float64
	GeofenceRadiusM   float64
}

// Load reads configuration from environment variables with sensible defaults.
func Load() (*Config, error) {
	dbURL := getEnv("DATABASE_URL", "postgres://postgres:password@localhost:5432/fleet_track")
	mqttBroker := getEnv("MQTT_BROKER", "tcp://localhost:1883")
	mqttClientID := getEnv("MQTT_CLIENT_ID", "telemetry-service")
	mqttTopic := getEnv("MQTT_TOPIC", "fleet/vehicle/+/location")

	rabbitURL := getEnv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/")
	geofenceExchange := getEnv("GEOFENCE_EXCHANGE", "geofence_alerts")

	// Target coordinate defaults: Jakarta (Monas area) — override via env in production
	targetLat := parseFloat("GEOFENCE_TARGET_LAT", -6.1754)
	targetLng := parseFloat("GEOFENCE_TARGET_LNG", 106.8272)
	radiusM := parseFloat("GEOFENCE_RADIUS_M", 50.0)

	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL must be set")
	}
	if rabbitURL == "" {
		return nil, fmt.Errorf("RABBITMQ_URL must be set")
	}

	return &Config{
		DatabaseURL:       dbURL,
		MQTTBroker:        mqttBroker,
		MQTTClientID:      mqttClientID,
		MQTTTopic:         mqttTopic,
		MQTTQOS:           1,
		RabbitMQURL:       rabbitURL,
		GeofenceExchange:  geofenceExchange,
		GeofenceTargetLat: targetLat,
		GeofenceTargetLng: targetLng,
		GeofenceRadiusM:   radiusM,
	}, nil
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return fallback
}

func parseFloat(key string, fallback float64) float64 {
	val, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	f, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return fallback
	}
	return f
}
