BEGIN;
ALTER TABLE users ADD COLUMN name text;
UPDATE users SET name=username;
ALTER TABLE users ALTER COLUMN name SET NOT NULL;
CREATE TABLE booking_participants (
 id text PRIMARY KEY,
 booking_id text NOT NULL REFERENCES bookings(id),
 user_id text NOT NULL REFERENCES users(id),
 response text NOT NULL DEFAULT 'pending' CHECK (response IN ('pending','accepted','declined')),
 checked_in_at timestamptz,
 checked_in_by text REFERENCES users(id),
 deleted_at timestamptz
);
CREATE UNIQUE INDEX booking_participants_active ON booking_participants(booking_id,user_id) WHERE deleted_at IS NULL;
CREATE TABLE participant_seed_ledger (
 seed_id text PRIMARY KEY,
 user_id text NOT NULL UNIQUE REFERENCES users(id)
);
COMMIT;
