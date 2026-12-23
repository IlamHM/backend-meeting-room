BEGIN;
CREATE TABLE booking_idempotency (
 user_id text NOT NULL REFERENCES users(id), key text NOT NULL,
 payload jsonb NOT NULL, response bytea NOT NULL, expires_at timestamptz NOT NULL,
 PRIMARY KEY (user_id, key)
);
CREATE TABLE booking_history (
 id text PRIMARY KEY, booking_id text NOT NULL REFERENCES bookings(id),
 allocation_id text REFERENCES booking_allocations(id), actor_id text REFERENCES users(id),
 action text NOT NULL, occurred_at timestamptz NOT NULL DEFAULT now(),
 before_state jsonb, after_state jsonb NOT NULL
);
CREATE TABLE notifications (
 id text PRIMARY KEY, recipient_id text NOT NULL REFERENCES users(id),
 type text NOT NULL, booking_id text NOT NULL REFERENCES bookings(id),
 allocation_id text REFERENCES booking_allocations(id),
 created_at timestamptz NOT NULL DEFAULT now(), read_at timestamptz
);
COMMIT;
