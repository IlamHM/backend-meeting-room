# Backend setup

Set `DATABASE_URL` to a PostgreSQL database whose user can create the `pgcrypto` and `btree_gist` extensions. From this directory run `go run ./cmd/setup migrate` to apply embedded migrations. The runner serializes concurrent executions and rejects changes to applied migration files.

For local development only, set `SEED_PASSWORD` to a password of at least 12 characters and run `go run ./cmd/setup seed`. This applies migrations first and inserts `user1`, `admin1`, and two rooms if absent. Both users receive the supplied password on initial insertion; rerunning does not reset passwords or overwrite existing records. Do not use these accounts in production.

Run the API with `go run ./cmd/api` and tests with `go test ./...`. Migration and seed require a real PostgreSQL instance; the API does not apply migrations automatically.
