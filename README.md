# SecureAuth development environment

SecureAuth is a Go modular monolith with a React/Vite frontend. The local Compose stack provides PostgreSQL, Redis, single-broker Kafka in KRaft mode, Kafka UI, and Portainer.

## Local ports

These ports avoid existing applications on this machine:

| Service | Address |
| --- | --- |
| Go API | `http://localhost:8083` |
| Swagger UI | `http://localhost:8084` |
| React/Vite | `http://localhost:5174` |
| PostgreSQL | `localhost:5435` |
| Redis | `localhost:6382` |
| Kafka | `localhost:9092` |
| Kafka UI | `http://localhost:8082` |
| Portainer | `https://localhost:9443` |

The original requested ports 5432, 6380, 8080, 8081, and 5173 were already occupied. Existing processes were left running.

## Start the environment

In PowerShell, start infrastructure from the backend directory:

```powershell
Set-Location P:\platform-based
docker compose up -d --wait
```

Apply database changes explicitly; the API does not create tables at startup:

```powershell
go run .\cmd\migrate
```

Run the API in a separate terminal:

```powershell
Set-Location P:\platform-based
go run .\cmd\api
```

Run the frontend in another terminal:

```powershell
Set-Location P:\platform-based-fe
npm run dev
```

The frontend reads `VITE_API_BASE_URL` and `VITE_PORT` from its local `.env`. The backend reads its connection settings and allowed origins from the backend `.env`. Keep local `.env` files private; `.env.example` files contain placeholders.

## Health and checks

Open `http://localhost:8084` to explore the API in the Swagger UI Docker container. It serves the OpenAPI document from `internal/api/docs/openapi.yaml`. The API also serves the Swagger UI at `http://localhost:8083/swagger/` and the OpenAPI document at `http://localhost:8083/openapi.yaml` (the embedded UI uses unpkg assets).

The API checks PostgreSQL, authenticated Redis, and Kafka connectivity during startup. Health routes probe their corresponding service and return `503` when it is unavailable:

- `GET /health`
- `GET /health/db`
- `GET /health/redis`
- `GET /health/kafka`

The Kafka Compose setup creates `secureauth.events` with three partitions and replication factor one. The database outbox dispatcher claims rows safely across instances and publishes them at least once; consumers should deduplicate using the event ID. The initial schema and transactional outbox helper are infrastructure groundwork, not a claim of end-to-end exactly-once delivery.

Run backend and frontend checks with:

```powershell
Set-Location P:\platform-based
go test ./...
go vet ./...
Set-Location P:\platform-based-fe
npm run lint
npm run build
```
