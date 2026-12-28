BEGIN;
-- Each earned ticket is an immutable receipt for one real first clear. The
-- authoritative balance is count(receipts) minus total spent, never a cache.
CREATE TABLE IF NOT EXISTS guest_ticket_grants (
    profile_id uuid NOT NULL, campaign_version text NOT NULL, node_id text NOT NULL,
    reward_kind text NOT NULL CHECK (reward_kind = 'earned_ticket'),
    PRIMARY KEY (profile_id,campaign_version,node_id,reward_kind),
    FOREIGN KEY (profile_id,campaign_version,node_id)
        REFERENCES guest_campaign_clears(profile_id,campaign_version,node_id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS guest_recruitment (
    profile_id uuid NOT NULL REFERENCES guest_profiles(id) ON DELETE CASCADE,
    pool_version text NOT NULL CHECK (pool_version='shoal.v1'),
    spent integer NOT NULL CHECK (spent BETWEEN 0 AND 12),
    misses integer NOT NULL CHECK (misses BETWEEN 0 AND 2),
    PRIMARY KEY(profile_id,pool_version)
);
CREATE TABLE IF NOT EXISTS guest_hero_copies (
    profile_id uuid NOT NULL, hero_id text NOT NULL,
    quantity bigint NOT NULL CHECK (quantity >= 0),
    PRIMARY KEY(profile_id,hero_id),
    FOREIGN KEY(profile_id,hero_id) REFERENCES guest_heroes(profile_id,hero_id) ON DELETE CASCADE
);
CREATE OR REPLACE FUNCTION shoal_v1_eligible(v text,n text) RETURNS boolean
LANGUAGE sql IMMUTABLE AS $$ SELECT v='campaign.v1' AND n ~ '^stage-[12]-[1-6]$' $$;
CREATE OR REPLACE FUNCTION shoal_v1_first_clear() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO guest_ticket_grants VALUES(NEW.profile_id,NEW.campaign_version,NEW.node_id,'earned_ticket')
    ON CONFLICT DO NOTHING;
    RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER shoal_first_clear AFTER INSERT ON guest_campaign_clears FOR EACH ROW
WHEN (shoal_v1_eligible(NEW.campaign_version,NEW.node_id)) EXECUTE FUNCTION shoal_v1_first_clear();
-- Creating the trigger takes a table lock through commit. The same key is used
-- in both paths, so an in-flight campaign transaction cannot fall between them.
INSERT INTO guest_ticket_grants
SELECT profile_id,campaign_version,node_id,'earned_ticket'
FROM guest_campaign_clears WHERE shoal_v1_eligible(campaign_version,node_id)
ON CONFLICT DO NOTHING;
INSERT INTO schema_migrations(version) VALUES(6) ON CONFLICT DO NOTHING;
COMMIT;
