package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"strings"
	"time"
)

type TemperatureResponse struct {
	Value       float64   `json:"value"`
	Unit        string    `json:"unit"`
	Timestamp   time.Time `json:"timestamp"`
	Location    string    `json:"location"`
	Status      string    `json:"status"`
	SensorID    string    `json:"sensor_id"`
	SensorType  string    `json:"sensor_type"`
	Description string    `json:"description"`
}

func locationBySensorID(sensorID string) string {
	switch sensorID {
	case "1":
		return "Living Room"
	case "2":
		return "Bedroom"
	case "3":
		return "Kitchen"
	default:
		return "Unknown"
	}
}

func sensorIDByLocation(location string) string {
	switch location {
	case "Living Room":
		return "1"
	case "Bedroom":
		return "2"
	case "Kitchen":
		return "3"
	default:
		return "0"
	}
}

func generateTemperature(location, sensorID string) TemperatureResponse {
	value := 18.0 + rand.Float64()*10.0
	value = float64(int(value*100)) / 100

	return TemperatureResponse{
		Value:       value,
		Unit:        "°C",
		Timestamp:   time.Now().UTC(),
		Location:    location,
		Status:      "active",
		SensorID:    sensorID,
		SensorType:  "temperature",
		Description: fmt.Sprintf("Temperature in %s: %.2f°C", location, value),
	}
}

func handleTemperature(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/temperature")

	var location, sensorID string

	if path != "" && path != "/" {
		// GET /temperature/:sensorId
		sensorID = strings.TrimPrefix(path, "/")
		location = locationBySensorID(sensorID)
	} else {
		// GET /temperature?location=X
		location = r.URL.Query().Get("location")
		sensorID = r.URL.Query().Get("sensor_id")

		if location == "" && sensorID != "" {
			location = locationBySensorID(sensorID)
		}
		if sensorID == "" && location != "" {
			sensorID = sensorIDByLocation(location)
		}
		if location == "" && sensorID == "" {
			location = "Unknown"
			sensorID = "0"
		}
	}

	resp := generateTemperature(location, sensorID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func main() {
	http.HandleFunc("/temperature", handleTemperature)
	http.HandleFunc("/temperature/", handleTemperature)
	http.HandleFunc("/health", handleHealth)

	fmt.Println("Temperature API starting on :8081")
	if err := http.ListenAndServe(":8081", nil); err != nil {
		fmt.Printf("Failed to start server: %v\n", err)
	}
}
