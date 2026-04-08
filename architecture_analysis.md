# Fleet Track Core - Architecture & System Analysis

This document breaks down the rationale behind the technical decisions in your clean architecture refactor, explains the data flow, highlights potential edge cases, and provides a prompt you can pass to Gemini (or another LLM) to generate Mermaid diagrams of your system.

---

## 1. Prompt for Diagram Generation

Copy the text box below and paste it into Gemini to generate the visual sequence and architecture diagrams for your system.

```text
Please act as an Expert Software Architect. I have a vehicle fleet tracking backend built in Go using Clean Architecture. The stack includes PostgreSQL + PostGIS, RabbitMQ, Mosquitto (MQTT), and Fiber v3. 

Please generate two detailed Mermaid.js diagrams for me:

**1. System Architecture Diagram (graph TD)**
Showing the relationships between:
- Vehicle IoT Devices (Publishers)
- API Clients (Consumers)
- `cmd/ingestor` (MQTT Subscriber background service)
- `cmd/api` (REST API server)
- `Mosquitto` (MQTT Broker)
- `PostgreSQL` (PostGIS database)
- `RabbitMQ` (Message broker for Geofence Alerts)

**2. Data Flow Sequence Diagram (sequenceDiagram)**
Detailing the 'Ingestion and Geofence' flow with the following exact steps:
1. Vehicle publishes location JSON to Mosquitto (MQTT, Topic: fleet/vehicle/+/location).
2. The `ingestor` service (Subscriber) picks up the message.
3. `ingestor` calls the `Clean Architecture Service Layer` (Ingest method).
4. `Service Layer` calls `Postgres Repository` to INSERT the location (ST_MakePoint).
5. `Service Layer` calls `Postgres Repository` again to check ST_DWithin (50m radius).
6. IF the vehicle is within 50m, `Service Layer` calls `RabbitMQ Publisher`.
7. `RabbitMQ Publisher` sends a GeofenceAlert JSON to the `geofence_alerts` topic exchange.

Ensure the diagrams use modern styling, clear formatting, and highlight the Clean Architecture boundaries (Transport -> Service -> Repository/Queue).
```

---

## 2. Why Choose This Stack?

Here is the strategic reasoning behind selecting these specific technologies.

### Go 1.25+
* **Why:** Go is famously efficient for high-throughput network applications. It compiles to a single, small binary with virtually no cold-start time and has a highly optimized garbage collector. 
* **Benefit:** Perfect for IoT telemetry where thousands of vehicles might ping their location simultaneously.

### Clean Architecture
* **Why:** We separated the code into `domain`, `repository`, `service`, `transport`, and `queue`. 
* **Benefit:** It isolates your core business rules. If you ever decide to swap RabbitMQ for Apache Kafka, or MQTT for HTTP webhooks, your `service` and `domain` code **do not change**. It makes the system testable, maintainable, and highly modular.

### Fiber v3
* **Why:** Fiber is an Express-inspired web framework built on top of `fasthttp` (one of the fastest HTTP engines in Go). 
* **Benefit:** It achieves zero memory allocations for routing. When querying a massive history dataset, Fiber ensures the HTTP overhead doesn't become the bottleneck.

### PostGIS (PostgreSQL)
* **Why:** Native PostgreSQL is great, but PostGIS turns it into a spatial powerhouse. 
* **Benefit:** Instead of fetching thousands of coordinates into Go memory and doing Haversine math manually to check distances, we delegate this to the `ST_DWithin` function in the database using a custom `GEOGRAPHY(POINT)` column. Paired with a `GIST` index, this spatial math executes in sub-milliseconds.

### RabbitMQ & Mosquitto
* **Why:** Mosquitto handles lightweight IoT protocols (MQTT) with low battery/data usage for vehicles. RabbitMQ provides durable message queuing for enterprise backend services. 
* **Benefit:** They serve two different purposes. Mosquitto is the *front door* taking high-speed hits from vehicles. RabbitMQ is the *backdoor communication channel* saying, "Hey billing/notification services, a vehicle breached a geofence!"

---

## 3. Understanding the Flow

Let's dissect the primary data flow: **Ingest → Store → Evaluate → Alert**.

1. **Transport Layer (`internal/transport/mqtt`)**: 
   - A vehicle sends `{"id":"V1","lat":-6.2,"lng":106.9,"ts":123456}` to `Mosquitto`.
   - The Go MQTT Subscriber picks it up. **Its only job is to decode the JSON** and pass it to the 'Brain' (the Service layer).
2. **Service Layer (`internal/service`)**: 
   - Receives the coordinate. 
   - Instructs the Repository: *"Save this to the database."*
3. **Repository Layer (`internal/repository`)**: 
   - Executes the `INSERT` SQL query. PostGIS converts raw lat/lng into a massive binary geographic point.
4. **Service Layer (Evaluation phase)**: 
   - Instructs the Repository: *"Tell me if this point is within 50 meters of Monas (-6.1754, 106.8272)."* 
   - The DB executes `ST_DWithin` utilizing the spatial index.
5. **Queue Layer (`internal/queue`)**: 
   - If the DB says `true` (within 50m), the Service calls the Publisher.
   - The Publisher converts the event into an Alert JSON and sends it to RabbitMQ. If the DB said `false`, the flow gracefully ends.

> **Why do the DB check *after* saving?** 
> Telemetry data is historical truth. Even if a vehicle enters a restricted geofence, we must store their exact entry coordinates for the audit logs *before* we alert anyone about it.

---

## 4. Known Edge Cases & Trade-offs

Because of our specific architectural choices, you must be aware of the following edge cases:

### Edge Case 1: Out-of-Order Telemetry 
* **Scenario:** A vehicle drives through a tunnel (no signal), enters a geofence, exits it, and then reconnects to the network. It dumps all 20 of its offline coordinates instantly.
* **Risk:** The ingestor processes them out of order. A geofence breach alert might fire *after* the vehicle actually left the area. 
* **Mitigation:** The `GeofenceAlert` object sent to RabbitMQ includes the *vehicle's timestamp*, not the current server time. Downstream consumers must check this timestamp before acting.

### Edge Case 2: The "Ping Pong" Breach
* **Scenario:** A vehicle is parked exactly on the 50-meter line of the Geofence boundary. GPS jitter causes its coordinate to drift back and forth (49m, 51m, 49m) every second.
* **Risk:** The service will spam RabbitMQ with hundreds of `GEOFENCE_ENTERED` alerts. 
* **Mitigation:** Currently, this architecture is stateless. To fix this, you would need to implement an "Active Breaches" cache (using Redis) to track if a vehicle is *already* inside the geofence, and employ a "debounce" or hysteresis radius (e.g., alert on crossing 50m inner, reset state holding on 55m outer).

### Edge Case 3: RabbitMQ Downtime
* **Scenario:** RabbitMQ crashes or the network partition disconnects the Go ingestor from RabbitMQ.
* **Risk:** A vehicle enters the geofence, but the publisher fails to send the alert.
* **Our Architecture Choice:** Look at `service/location.go` inside the `Ingest` function. If the publisher returns an error, we **only log a Warning**, we do not crash or revert the database transaction. *Location persistence* takes priority over *Geofence alerting*.

### Edge Case 4: OOM (Out of Memory) on History Queries
* **Scenario:** A client queries `/history?start=2020-01-01&end=2026-01-01` for the entire fleet, representing 50 million rows.
* **Risk:** The API tries to load 50 million rows into Go slice memory, crashing the container.
* **Our Architecture Choice:** Look at `repository/postgres.go`. The history query has a hardcoded `LIMIT 500`. If a user queries massive ranges, they only get the first 500 results. If you need massive exports, you would need to implement cursor-based pagination.
