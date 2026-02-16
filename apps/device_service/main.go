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

type Device struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Location    string    `json:"location"`
	Status      string    `json:"status"`
	IsOn        bool      `json:"is_on"`
	LastUpdated time.Time `json:"last_updated"`
	CreatedAt   time.Time `json:"created_at"`
}

type DeviceCreate struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Location string `json:"location"`
}

type DeviceControl struct {
	IsOn bool `json:"is_on"`
}

func initDB() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@postgres:5432/devicedb?sslmode=disable"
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
		CREATE TABLE IF NOT EXISTS devices (
			id SERIAL PRIMARY KEY,
			name VARCHAR(100) NOT NULL,
			type VARCHAR(50) NOT NULL,
			location VARCHAR(100) NOT NULL,
			status VARCHAR(20) NOT NULL DEFAULT 'active',
			is_on BOOLEAN NOT NULL DEFAULT false,
			last_updated TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_devices_type ON devices(type);
		CREATE INDEX IF NOT EXISTS idx_devices_location ON devices(location);
	`)
	if err != nil {
		log.Fatalf("Failed to create table: %v", err)
	}
}

func handleGetDevices(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`
		SELECT id, name, type, location, status, is_on, last_updated, created_at
		FROM devices ORDER BY id
	`)
	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		log.Printf("Error querying devices: %v", err)
		return
	}
	defer rows.Close()

	var devices []Device
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.Name, &d.Type, &d.Location, &d.Status, &d.IsOn, &d.LastUpdated, &d.CreatedAt); err != nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		devices = append(devices, d)
	}

	if devices == nil {
		devices = []Device{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(devices)
}

func handleCreateDevice(w http.ResponseWriter, r *http.Request) {
	var input DeviceCreate
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	if input.Name == "" || input.Type == "" || input.Location == "" {
		http.Error(w, "name, type and location are required", http.StatusBadRequest)
		return
	}

	var d Device
	err := db.QueryRow(`
		INSERT INTO devices (name, type, location)
		VALUES ($1, $2, $3)
		RETURNING id, name, type, location, status, is_on, last_updated, created_at
	`, input.Name, input.Type, input.Location).Scan(
		&d.ID, &d.Name, &d.Type, &d.Location, &d.Status, &d.IsOn, &d.LastUpdated, &d.CreatedAt,
	)
	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		log.Printf("Error creating device: %v", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(d)
}

func handleGetDevice(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimPrefix(r.URL.Path, "/api/v1/devices/")
	// Check if this is a control request
	if strings.HasSuffix(idStr, "/control") {
		handleControlDevice(w, r)
		return
	}

	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid device ID", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodGet:
		var d Device
		err = db.QueryRow(`
			SELECT id, name, type, location, status, is_on, last_updated, created_at
			FROM devices WHERE id = $1
		`, id).Scan(&d.ID, &d.Name, &d.Type, &d.Location, &d.Status, &d.IsOn, &d.LastUpdated, &d.CreatedAt)
		if err == sql.ErrNoRows {
			http.Error(w, "Device not found", http.StatusNotFound)
			return
		} else if err != nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(d)

	case http.MethodDelete:
		result, err := db.Exec("DELETE FROM devices WHERE id = $1", id)
		if err != nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}
		rows, _ := result.RowsAffected()
		if rows == 0 {
			http.Error(w, "Device not found", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func handleControlDevice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api/v1/devices/")
	idStr := strings.TrimSuffix(path, "/control")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid device ID", http.StatusBadRequest)
		return
	}

	var input DeviceControl
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	var d Device
	err = db.QueryRow(`
		UPDATE devices SET is_on = $1, last_updated = NOW()
		WHERE id = $2
		RETURNING id, name, type, location, status, is_on, last_updated, created_at
	`, input.IsOn, id).Scan(
		&d.ID, &d.Name, &d.Type, &d.Location, &d.Status, &d.IsOn, &d.LastUpdated, &d.CreatedAt,
	)
	if err == sql.ErrNoRows {
		http.Error(w, "Device not found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		log.Printf("Error controlling device: %v", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(d)
}

func handleDevices(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		handleGetDevices(w, r)
	case http.MethodPost:
		handleCreateDevice(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func main() {
	initDB()

	http.HandleFunc("/health", handleHealth)
	http.HandleFunc("/api/v1/devices", handleDevices)
	http.HandleFunc("/api/v1/devices/", handleGetDevice)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8083"
	}

	fmt.Printf("Device Service starting on :%s\n", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
