BEGIN;
CREATE TABLE users (
    id text PRIMARY KEY,
    username text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    role text NOT NULL CHECK (role IN ('user', 'admin'))
);
CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id text NOT NULL REFERENCES users(id),
    expires_at timestamptz NOT NULL
);
CREATE TABLE rooms (
    id text PRIMARY KEY,
    name text NOT NULL,
    capacity integer NOT NULL CHECK (capacity > 0),
    inactive_start timestamptz,
    inactive_end timestamptz,
    CHECK (inactive_start IS NOT NULL OR inactive_end IS NULL),
    CHECK (inactive_end IS NULL OR inactive_end > inactive_start)
);
COMMIT;
