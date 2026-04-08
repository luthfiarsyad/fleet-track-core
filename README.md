# Fleet Tracking System (Transjakarta Backend Test)

A high-performance vehicle fleet tracking backend built with **Go**, **PostgreSQL/PostGIS**, **RabbitMQ**, and **MQTT**.

## 🏗 Architecture
The system follows **Clean Architecture** principles, ensuring separation of concerns and peak performance:

- **`cmd/api`**: REST server providing vehicle location and history.
- **`cmd/ingestor`**: MQTT Subscriber that validates and persists locations and checks geofences.
- **`cmd/worker`**: RabbitMQ Consumer that processes geofence alerts.
- **`internal/domain`**: Business entities and data models (Pure Go).
- **`internal/service`**: Core logic (Ingestion, Geofence calculation).
- **`internal/repository`**: PostgreSQL/PostGIS implementation.

## 🚀 How to Run

### 1. Start the entire system
Ensure you have Docker and Docker Compose installed. Run:
```bash
docker-compose up -d --build
```
This starts:
- **PostgreSQL/PostGIS**: Database (Port 5432)
- **RabbitMQ**: Message Broker (Port 5672, UI at 15672)
- **Mosquitto**: MQTT Broker (Port 1883)
- **API**: Fleet API (Port 8080)
- **Ingestor**: MQTT Ingestion Service
- **Worker**: Alert Processing Service

### 2. Verify with Mock Simulation
Run the provided vehicle simulator to start a "virtual bus" journey to Monas:
```bash
go run mock/main.go
```

### 3. Check the Result
- **Logs**: Monitor the alerts in real-time:
  ```bash
  docker logs -f fleet_worker
  ```
- **Postman**: Import `fleet-track.postman_collection.json` and use:
  - `GET /vehicles/:vehicle_id/location`
  - `GET /vehicles/:vehicle_id/history`

## 📊 Technical Features
- **Geofencing**: Uses PostGIS `ST_DWithin` for sub-millisecond 50m radius checks.
- **Time-Series**: Geography indexes optimized for fast historical queries.
- **Event-Driven**: Asynchronous alerting via RabbitMQ (decpupled logic).
- **Schema Compliance**: 
  - Table: `vehicle_locations`
  - MQTT Payload: `vehicle_id`, `latitude`, `longitude`, `timestamp`.
  - RabbitMQ Alert Format: Nested location + Unix timestamp.

---
*Created for the Transjakarta Backend Engineer Technical Test.*
