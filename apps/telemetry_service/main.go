package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

var db *sql.DB

type Telemetry struct {
	ID         int       `json:"id"`
	SensorID   int       `json:"sensor_id"`
	Value      float64   `json:"value"`
	Unit       string    `json:"unit"`
	RecordedAt time.Time `json:"recorded_at"`
	CreatedAt  time.Time `json:"created_at"`
}

type TelemetryCreate struct {
	SensorID int     `json:"sensor_id"`
	Value    float64 `json:"value"`
	Unit     string  `json:"unit"`
}

func initDB() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@postgres:5432/telemetrydb?sslmode=disable"
	}

	var err error
	for i := 0; i < 30; i++ {
		db, err = sql.Open("postgres", dsn)
		if err == nil {
			err = db.Ping()
			if err == nil {
				break
			}
		}
		log.Printf("Waiting for database... attempt %d", i+1)
		time.Sleep(time.Second)
	}
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS telemetry (
			id SERIAL PRIMARY KEY,
			sensor_id INT NOT NULL,
			value FLOAT NOT NULL,
			unit VARCHAR(20) DEFAULT '°C',
			recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_telemetry_sensor_id ON telemetry(sensor_id);
		CREATE INDEX IF NOT EXISTS idx_telemetry_recorded_at ON telemetry(recorded_at);
	`)
	if err != nil {
		log.Fatalf("Failed to create table: %v", err)
	}
}

func handleCreateTelemetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var input TelemetryCreate
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	if input.Unit == "" {
		input.Unit = "°C"
	}

	var t Telemetry
	err := db.QueryRow(`
		INSERT INTO telemetry (sensor_id, value, unit)
		VALUES ($1, $2, $3)
		RETURNING id, sensor_id, value, unit, recorded_at, created_at
	`, input.SensorID, input.Value, input.Unit).Scan(
		&t.ID, &t.SensorID, &t.Value, &t.Unit, &t.RecordedAt, &t.CreatedAt,
	)
	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		log.Printf("Error inserting telemetry: %v", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(t)
}

func handleGetTelemetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api/v1/telemetry/")
	sensorID, err := strconv.Atoi(path)
	if err != nil {
		http.Error(w, "Invalid sensor ID", http.StatusBadRequest)
		return
	}

	limitStr := r.URL.Query().Get("limit")
	limit := 100
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	rows, err := db.Query(`
		SELECT id, sensor_id, value, unit, recorded_at, created_at
		FROM telemetry
		WHERE sensor_id = $1
		ORDER BY recorded_at DESC
		LIMIT $2
	`, sensorID, limit)
	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		log.Printf("Error querying telemetry: %v", err)
		return
	}
	defer rows.Close()

	var results []Telemetry
	for rows.Next() {
		var t Telemetry
		if err := rows.Scan(&t.ID, &t.SensorID, &t.Value, &t.Unit, &t.RecordedAt, &t.CreatedAt); err != nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		results = append(results, t)
	}

	if results == nil {
		results = []Telemetry{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func main() {
	initDB()

	http.HandleFunc("/health", handleHealth)
	http.HandleFunc("/api/v1/telemetry", handleCreateTelemetry)
	http.HandleFunc("/api/v1/telemetry/", handleGetTelemetry)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8082"
	}

	fmt.Printf("Telemetry Service starting on :%s\n", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
