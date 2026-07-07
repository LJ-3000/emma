# EMMA - MockAPI Service

A Go HTTP service backed by PostgreSQL that serves configurable mock API responses. EMMA accepts arbitrary HTTP requests and returns configured responses using method + exact path + optional request body matching.

## Features

- **Public mock endpoints** - any non-reserved path returns the configured mock response
- **Body-aware matching** - semantic JSON/XML comparison, byte-for-byte fallback
- **Management API** under `/_mockapi/` for CRUD, bulk insert, import, and upsert
- **Request logging** with filtering by method, path, status, and time range
- **Cache support** - immediate (default) or TTL-based cached lookup mode
- **RFC 7807** error responses throughout

## Quick Start

```bash
# Set required environment variable
export MOCKAPI_DATABASE_URL="postgres://localhost:5432/emma?sslmode=disable"
export MOCKAPI_DATABASE_USERNAME="user"
export MOCKAPI_DATABASE_PASSWORD="pass"

# Run database migration
PGUSER="$MOCKAPI_DATABASE_USERNAME" PGPASSWORD="$MOCKAPI_DATABASE_PASSWORD" psql "$MOCKAPI_DATABASE_URL" -f migrations/001_initial.sql

# Build and run
go build -o emma ./cmd/emma
./emma
```

## Configuration

| Variable | Default | Description |
|---|---|---|
| `MOCKAPI_DATABASE_URL` | (required) | PostgreSQL connection string without credentials |
| `MOCKAPI_DATABASE_USERNAME` | empty | PostgreSQL username to inject into `MOCKAPI_DATABASE_URL` |
| `MOCKAPI_DATABASE_PASSWORD` | empty | PostgreSQL password to inject into `MOCKAPI_DATABASE_URL` |
| `MOCKAPI_BIND_ADDR` | `127.0.0.1:8080` | Server bind address |
| `MOCKAPI_LOOKUP_MODE` | `immediate` | `immediate` or `cached` |
| `MOCKAPI_CACHE_TTL` | (required if cached) | Cache TTL (e.g., `30s`, `5m`) |
| `MOCKAPI_MAX_MATCH_BODY_BYTES` | `1048576` (1 MiB) | Max body size for matching |
| `MOCKAPI_MAX_BULK_ROUTES` | `500` | Max routes per bulk/import |
| `MOCKAPI_LOG_REQUEST_HEADERS` | `true` | Capture request headers in logs |
| `MOCKAPI_MAX_LOG_BODY_BYTES` | `1048576` (1 MiB) | Max body size in logs |

## Management API

| Method | Endpoint | Description |
|---|---|---|
| `POST` | `/_mockapi/routes` | Create a single route |
| `GET` | `/_mockapi/routes` | List routes (enabled by default) |
| `GET` | `/_mockapi/routes/{id}` | Get a route by ID |
| `PUT` | `/_mockapi/routes/{id}` | Update a route |
| `DELETE` | `/_mockapi/routes/{id}` | Delete a route |
| `PUT` | `/_mockapi/routes` | Upsert a route |
| `POST` | `/_mockapi/routes/bulk` | Bulk insert routes (atomic) |
| `POST` | `/_mockapi/routes/import` | Import routes (merge/upsert, supports `?dryRun=true`) |
| `GET` | `/_mockapi/logs` | List request logs |
| `GET` | `/_mockapi/logs/{id}` | Get a request log |

## Example

```bash
# Create a mock route
curl -X POST http://localhost:8080/_mockapi/routes \
  -H "Content-Type: application/json" \
  -d '{
    "method": "GET",
    "path": "/api/users",
    "response": {
      "status": 200,
      "headers": "Content-Type: application/json",
      "body": "[{\"id\":1,\"name\":\"Alice\"}]"
    }
  }'

# Hit the mock
curl http://localhost:8080/api/users
# => [{"id":1,"name":"Alice"}]
```

## Testing

```bash
go test ./...
```

## Project Structure

```
cmd/emma/           - Main entrypoint
internal/
  config/           - Environment-based configuration
  domain/           - Core types and repository interface
  canonical/        - JSON/XML/opaque canonicalization and hashing
  headerval/        - Response header validation
  problem/          - RFC 7807 problem+json helpers
  postgres/         - PostgreSQL repository implementation
  cache/            - Route lookup cache layer
  handler/          - HTTP handlers (management + public mock)
migrations/         - SQL migration files
```
Enterprise managed mock api
