# 🌙 NiteLog
## 🛠️ Stack

### Frontend
- Vite + Typescript + React
- TailwindCSS + CSS

### Backend
- Golang + Rust (Future)
- PostgreSQL + sqlc

## Database
The API applies the migrations in `backend/sql/schema` (goose) every time it starts. To change the schema, add a new numbered file there and run `sqlc generate` in `backend`.

A database created before the migrations existed has to be recreated once. This erases its data:

```sh
docker compose down -v
docker compose up -d
```

### Backend tests
Tests that need Postgres are skipped unless `TEST_DATABASE_URL` is set. Each test uses its own temporary schema, so any development database works:

```sh
cd backend
TEST_DATABASE_URL="postgres://admin:password@localhost:5432/db?sslmode=disable" go test ./...
```
