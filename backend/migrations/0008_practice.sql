BEGIN;
CREATE TABLE IF NOT EXISTS guest_practice_state(
 profile_id uuid PRIMARY KEY REFERENCES guest_profiles(id) ON DELETE CASCADE,
 revision bigint NOT NULL CHECK(revision>0)
);
CREATE TABLE IF NOT EXISTS guest_practice_slots(
 profile_id uuid NOT NULL,
 slot smallint NOT NULL CHECK(slot BETWEEN 1 AND 2),
 hero_id text NOT NULL,
 PRIMARY KEY(profile_id,slot),
 UNIQUE(profile_id,hero_id),
 FOREIGN KEY(profile_id,hero_id) REFERENCES guest_heroes(profile_id,hero_id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS guest_practice_battles(
 profile_id uuid NOT NULL REFERENCES guest_profiles(id) ON DELETE CASCADE,
 battle_id text NOT NULL, result bytea NOT NULL,
 PRIMARY KEY(profile_id,battle_id)
);
INSERT INTO schema_migrations(version) VALUES(8) ON CONFLICT DO NOTHING;
COMMIT;
