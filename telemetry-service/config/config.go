package config

import (
	"fmt"
	"os"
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
}

// Load reads configuration from environment variables with sensible defaults.
func Load() (*Config, error) {
	dbURL := getEnv("DATABASE_URL", "postgres://postgres:password@localhost:5432/fleet_track")
	mqttBroker := getEnv("MQTT_BROKER", "tcp://localhost:1883")
	mqttClientID := getEnv("MQTT_CLIENT_ID", "telemetry-service")
	mqttTopic := getEnv("MQTT_TOPIC", "fleet/vehicle/+/location")

	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL must be set")
	}

	return &Config{
		DatabaseURL:  dbURL,
		MQTTBroker:   mqttBroker,
		MQTTClientID: mqttClientID,
		MQTTTopic:    mqttTopic,
		MQTTQOS:      1,
	}, nil
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return fallback
}
