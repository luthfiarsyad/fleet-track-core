# fleet-track-core

A production-ready, high-performance vehicle fleet tracking backend built with **Go 1.25+**, **Fiber v3**, and **Clean Architecture**.

## Architecture

```
fleet-track-core/
├── cmd/
│   ├── api/main.go           # REST API server  — Fiber v3
│   └── ingestor/main.go      # MQTT subscriber  — geofence engine
├── internal/
│   ├── domain/               # Pure entities & interfaces (no framework deps)
│   │   ├── location.go
│   │   ├── alert.go
│   │   └── errors.go
│   ├── repository/           # pgx/v5 + PostGIS implementation
│   │   └── postgres.go
│   ├── service/              # Business orchestration: Save → Check → Alert
│   │   └── location.go
│   ├── transport/
│   │   ├── http/handler.go   # Fiber v3 HTTP handlers
│   │   └── mqtt/subscriber.go # Paho MQTT subscriber
│   └── queue/
│       └── rabbitmq.go       # amqp091-go alert publisher
├── build/
│   ├── api/Dockerfile
│   └── ingestor/Dockerfile
├── sql/init.sql              # PostGIS schema + optimized indexes
├── mosquitto/config/         # MQTT broker config
└── docker-compose.yml
```

### Data Flow (per MQTT message)

```
MQTT Broker → Subscriber.handleMessage()
  → service.Ingest()
      → repository.Save()          (PostGIS insert)
      → repository.IsWithinGeofence()  (ST_DWithin < 50m)
          → If breach → queue.Publish()  (RabbitMQ topic exchange)
```

---

## How to Run

### Prerequisites

- [Docker](https://www.docker.com/) & Docker Compose
- [Go 1.25+](https://go.dev/dl/) (for running binaries locally)
- [mosquitto-clients](https://mosquitto.org/download/) (for test publishing)

---

### Option 1 — Full Docker Stack (one-liner)

Starts PostgreSQL + PostGIS, RabbitMQ, Mosquitto, API server, and Ingestor all at once.

```sh
docker compose up -d
```

Services:
| Service      | URL / Port                    |
|--------------|-------------------------------|
| REST API     | http://localhost:8080         |
| RabbitMQ UI  | http://localhost:15672 (fleet/fleet_secret) |
| Mosquitto    | tcp://localhost:1883          |
| PostgreSQL   | localhost:5432                |

---

### Option 2 — Infra in Docker, Binaries Locally

#### Step 1 — Start infrastructure only

```sh
docker compose up -d postgres rabbitmq mosquitto
```

#### Step 2 — Run the REST API server

```sh
DATABASE_URL="postgres://fleet:fleet_secret@localhost:5432/fleet_track" \
  go run ./cmd/api
```

#### Step 3 — Run the MQTT Ingestor (in a second terminal)

```sh
DATABASE_URL="postgres://fleet:fleet_secret@localhost:5432/fleet_track" \
RABBITMQ_URL="amqp://fleet:fleet_secret@localhost:5672/" \
MQTT_BROKER_URL="tcp://localhost:1883" \
GEOFENCE_LAT="-6.1754" \
GEOFENCE_LNG="106.8272" \
GEOFENCE_RADIUS_M="50" \
  go run ./cmd/ingestor
```

---

## Testing

### Test REST API

```sh
# Get latest location for vehicle V1
curl http://localhost:8080/location/V1

# Get location history (RFC3339 timestamps)
curl "http://localhost:8080/history?vehicle_id=V1&start=2023-01-01T00:00:00Z&end=2026-12-31T23:59:59Z"

# Health check
curl http://localhost:8080/health
```

---

### Test a 50m Geofence Breach

The default target is **Monas, Jakarta** (`-6.1754, 106.8272`). The payload below places vehicle `V1` within 10m of that point, triggering a `GEOFENCE_ENTERED` alert to RabbitMQ.

```sh
mosquitto_pub \
  -h localhost \
  -t "fleet/vehicle/V1/location" \
  -m '{"id":"V1","lat":-6.1754,"lng":106.8272,"ts":'$(date +%s)'}'
```

Verify the alert appeared in RabbitMQ:
- Open http://localhost:15672 → Queues → bind a test queue to `geofence_alerts` with routing key `geofence.#`

To publish **outside** the 50m radius (no alert expected):

```sh
mosquitto_pub \
  -h localhost \
  -t "fleet/vehicle/V2/location" \
  -m '{"id":"V2","lat":-6.2000,"lng":106.9000,"ts":'$(date +%s)'}'
```

---

## Environment Variables

### `cmd/api`

| Variable       | Default | Description          |
|----------------|---------|----------------------|
| `DATABASE_URL` | —       | PostgreSQL DSN (required) |
| `PORT`         | `8080`  | HTTP listen port     |

### `cmd/ingestor`

| Variable              | Default                   | Description                     |
|-----------------------|---------------------------|---------------------------------|
| `DATABASE_URL`        | —                         | PostgreSQL DSN (required)       |
| `RABBITMQ_URL`        | —                         | AMQP DSN (required)             |
| `MQTT_BROKER_URL`     | `tcp://localhost:1883`    | Mosquitto broker URL            |
| `MQTT_CLIENT_ID`      | `fleet-ingestor`          | MQTT client identifier          |
| `MQTT_TOPIC`          | `fleet/vehicle/+/location`| MQTT topic filter               |
| `GEOFENCE_EXCHANGE`   | `geofence_alerts`         | RabbitMQ exchange name          |
| `GEOFENCE_LAT`        | `-6.1754`                 | Target geofence latitude        |
| `GEOFENCE_LNG`        | `106.8272`                | Target geofence longitude       |
| `GEOFENCE_RADIUS_M`   | `50`                      | Geofence radius in metres       |

---

## Performance Notes

- **pgxpool** configured with `MaxConns=20`, `MinConns=5`, health checks enabled.
- **Composite index** `(vehicle_id, created_at DESC)` enables index-only scans for `/location/:id`.
- **GIST index** on `GEOGRAPHY(POINT, 4326)` enables sub-millisecond `ST_DWithin` 50m checks.
- **Fiber v3** + fasthttp: zero-allocation request routing, no `net/http` overhead.
- History endpoint is capped at **500 rows** server-side to prevent unbounded memory allocation.
- Geofence and alert publishing failures are **non-fatal** — location records are never lost.
