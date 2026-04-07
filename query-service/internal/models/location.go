package models

import "time"

type VehicleLocation struct {
	ID        string    `json:"id"`
	VehicleID string    `json:"vehicle_id"`
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	Timestamp time.Time `json:"timestamp"`
}
