BEGIN;
CREATE TABLE IF NOT EXISTS guest_idle_cursors (
 profile_id uuid PRIMARY KEY REFERENCES guest_profiles(id) ON DELETE CASCADE,
 cursor_second bigint NOT NULL CHECK (cursor_second>=0),
 used_seconds bigint NOT NULL CHECK (used_seconds BETWEEN 0 AND 36000),
 coins_per_hour bigint NOT NULL CHECK (coins_per_hour BETWEEN 1 AND 1000000),
 whole_coins bigint NOT NULL CHECK (whole_coins BETWEEN 0 AND 10000000),
 remainder bigint NOT NULL CHECK (remainder BETWEEN 0 AND 3599)
);
INSERT INTO schema_migrations(version) VALUES(5) ON CONFLICT(version) DO NOTHING;
COMMIT;
