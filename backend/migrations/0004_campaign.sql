BEGIN;
CREATE TABLE IF NOT EXISTS guest_heroes (
    profile_id uuid NOT NULL REFERENCES guest_profiles(id) ON DELETE CASCADE,
    hero_id text NOT NULL CHECK (length(hero_id) BETWEEN 1 AND 64),
    level integer NOT NULL DEFAULT 1 CHECK(level BETWEEN 1 AND 10),
    PRIMARY KEY (profile_id, hero_id)
);
-- The immutable starter grant belongs to the profile, not to an HTTP session.
CREATE OR REPLACE FUNCTION campaign_v1_starters() RETURNS SETOF text
LANGUAGE sql IMMUTABLE AS $$
    VALUES ('orra'), ('iven'), ('vey'), ('tovrin'), ('saeli'),
           ('brannoc'), ('neme'), ('kirsa'), ('elun'), ('drost');
$$;
CREATE OR REPLACE FUNCTION campaign_v1_on_profile() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO guest_heroes(profile_id,hero_id) SELECT NEW.id, s FROM campaign_v1_starters() s;
    RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER guest_starter_heroes AFTER INSERT ON guest_profiles
FOR EACH ROW EXECUTE FUNCTION campaign_v1_on_profile();
INSERT INTO guest_heroes(profile_id, hero_id)
SELECT p.id, s FROM guest_profiles p CROSS JOIN campaign_v1_starters() s
WHERE NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=4)
ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS guest_campaign_clears (
    profile_id uuid NOT NULL REFERENCES guest_profiles(id) ON DELETE CASCADE,
    campaign_version text NOT NULL, node_id text NOT NULL, cleared_at timestamptz NOT NULL,
    PRIMARY KEY (profile_id,campaign_version,node_id)
);
-- A potentially large immutable battle replay is not a ledger command receipt.
CREATE TABLE IF NOT EXISTS guest_campaign_battles (
    profile_id uuid NOT NULL REFERENCES guest_profiles(id) ON DELETE CASCADE,
    battle_id text NOT NULL, result bytea NOT NULL,
    PRIMARY KEY (profile_id,battle_id)
);
INSERT INTO schema_migrations(version) VALUES(4) ON CONFLICT DO NOTHING;
COMMIT;
