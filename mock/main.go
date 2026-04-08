package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

const (
	brokerURL = "tcp://localhost:1883"
	vehicleID = "B1234XYZ"
	topic     = "/fleet/vehicle/" + vehicleID + "/location"
	interval  = 2 * time.Second
	steps     = 50

	// Monas, Jakarta (The Target Geofence Center)
	targetLat = -6.1754
	targetLng = 106.8272

	// Starting position (~1.8km away)
	startLat = -6.1919
	startLng = 106.8227
)

type locationPayload struct {
	VehicleID string  `json:"vehicle_id"`
	Lat       float64 `json:"latitude"`
	Lng       float64 `json:"longitude"`
	Ts        int64   `json:"timestamp"`
}

func main() {
	opts := paho.NewClientOptions().AddBroker(brokerURL).SetClientID("mock-vehicle-sim")
	client := paho.NewClient(opts)

	if token := client.Connect(); token.Wait() && token.Error() != nil {
		log.Fatalf("failed to connect to MQTT: %v", token.Error())
	}
	defer client.Disconnect(250)

	fmt.Println("--- Vehicle Simulator Started ---")
	fmt.Printf("Vehicle ID : %s\n", vehicleID)
	fmt.Printf("Broker     : %s\n", brokerURL)
	fmt.Printf("Start Pos  : %f, %f\n", startLat, startLng)
	fmt.Printf("Target Pos : %f, %f (Geofence Alert Zone)\n", targetLat, targetLng)
	fmt.Println("---------------------------------")

	latStep := (targetLat - startLat) / float64(steps)
	lngStep := (targetLng - startLng) / float64(steps)

	currentLat := startLat
	currentLng := startLng

	for i := 0; i <= steps; i++ {
		payload := locationPayload{
			VehicleID: vehicleID,
			Lat:       currentLat,
			Lng:       currentLng,
			Ts:        time.Now().Unix(),
		}

		data, _ := json.Marshal(payload)
		token := client.Publish(topic, 0, false, data)
		token.Wait()

		currentTime := time.Now().Format("15:04:05")
		dist := distance(currentLat, currentLng, targetLat, targetLng)
		fmt.Printf("[%s] PUBLISHED: %s -> Lat: %.6f, Lon: %.6f | Dist to Target: %.0fm\n", 
			currentTime, vehicleID, currentLat, currentLng, dist)

		if dist <= 50 {
			fmt.Println(">>> VEHICLE IN GEOFENCE ZONE! <<<")
		}

		currentLat += latStep
		currentLng += lngStep
		time.Sleep(interval)
	}

	fmt.Println("Simulation Complete. Vehicle reached target.")
}

// Simple Haversine approximation for distance in meters
func distance(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371000 // Earth radius in meters
	phi1 := lat1 * math.Pi / 180
	phi2 := lat2 * math.Pi / 180
	dphi := (lat2 - lat1) * math.Pi / 180
	dlambda := (lon2 - lon1) * math.Pi / 180

	a := math.Sin(dphi/2)*math.Sin(dphi/2) +
		math.Cos(phi1)*math.Cos(phi2)*
			math.Sin(dlambda/2)*math.Sin(dlambda/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return R * c
}
