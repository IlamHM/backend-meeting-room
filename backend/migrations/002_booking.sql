BEGIN;
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE booking_series (
    id text PRIMARY KEY,
    timezone text NOT NULL,
    frequency text NOT NULL CHECK (frequency IN ('daily', 'weekly')),
    first_date date NOT NULL,
    last_date date NOT NULL
);
CREATE TABLE bookings (
    id text PRIMARY KEY,
    owner_id text NOT NULL REFERENCES users(id),
    series_id text REFERENCES booking_series(id),
    deleted_at timestamptz
);
CREATE TABLE booking_allocations (
    id text PRIMARY KEY,
    booking_id text NOT NULL REFERENCES bookings(id),
    room_id text NOT NULL REFERENCES rooms(id),
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    status text NOT NULL CHECK (status IN ('booked', 'checked_in', 'cancelled', 'no_show')),
    CHECK (starts_at < ends_at),
    EXCLUDE USING gist (room_id WITH =, tstzrange(starts_at, ends_at, '[)') WITH &&)
        WHERE (status IN ('booked', 'checked_in'))
);
COMMIT;
