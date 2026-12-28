BEGIN;
ALTER TABLE guest_heroes ADD COLUMN IF NOT EXISTS equipment_rank smallint NOT NULL DEFAULT 0 CHECK(equipment_rank BETWEEN 0 AND 2),
 ADD COLUMN IF NOT EXISTS equipment_revision bigint NOT NULL DEFAULT 0 CHECK(equipment_revision>=0);
ALTER TABLE guest_campaign_battles ADD COLUMN IF NOT EXISTS snapshot bytea;
CREATE TABLE IF NOT EXISTS guest_equipment_instances (
 profile_id uuid NOT NULL REFERENCES guest_profiles(id) ON DELETE CASCADE,
 instance_id uuid NOT NULL DEFAULT gen_random_uuid(), definition_id text NOT NULL,
 definition_version text NOT NULL CHECK(definition_version='equipment.v1'),source_node text NOT NULL,
 campaign_version text NOT NULL DEFAULT 'campaign.v1' CHECK(campaign_version='campaign.v1'),
 PRIMARY KEY(profile_id,instance_id), UNIQUE(profile_id,definition_version,source_node,definition_id),
 FOREIGN KEY(profile_id,campaign_version,source_node) REFERENCES guest_campaign_clears(profile_id,campaign_version,node_id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS guest_equipped_items (
 profile_id uuid NOT NULL, hero_id text NOT NULL, slot text NOT NULL CHECK(slot IN ('grip','mantle','stride','seal')),instance_id uuid NOT NULL,
 PRIMARY KEY(profile_id,hero_id,slot), UNIQUE(profile_id,instance_id),
 FOREIGN KEY(profile_id,hero_id) REFERENCES guest_heroes(profile_id,hero_id) ON DELETE CASCADE,
 FOREIGN KEY(profile_id,instance_id) REFERENCES guest_equipment_instances(profile_id,instance_id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS guest_starter_copy_choices (
 profile_id uuid PRIMARY KEY REFERENCES guest_profiles(id) ON DELETE CASCADE,
 chosen_hero text, campaign_version text NOT NULL DEFAULT 'campaign.v1' CHECK(campaign_version='campaign.v1'),
 source_node text NOT NULL DEFAULT 'stage-1-6' CHECK(source_node='stage-1-6'),
 FOREIGN KEY(profile_id,campaign_version,source_node) REFERENCES guest_campaign_clears(profile_id,campaign_version,node_id) ON DELETE CASCADE,
 FOREIGN KEY(profile_id,chosen_hero) REFERENCES guest_heroes(profile_id,hero_id)
);
CREATE OR REPLACE FUNCTION equipment_v1_grant(owner_id uuid, node text) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO guest_equipment_instances(profile_id,definition_version,source_node,definition_id)
 SELECT owner_id,'equipment.v1',node,g.item FROM (VALUES
 ('stage-1-1','cadence-reed'),('stage-1-1','braced-loop'),('stage-1-2','impact-spindle'),('stage-1-2','ballast-loop'),
 ('stage-1-3','chalk-mantle'),('stage-1-4','tide-lining'),('stage-1-5','keel-heel'),('stage-1-6','hollow-last'),
 ('stage-2-1','silt-imprint'),('stage-2-2','split-imprint')) AS g(source,item)
 WHERE g.source=node ON CONFLICT(profile_id,definition_version,source_node,definition_id) DO NOTHING;
 IF node='stage-1-6' THEN
  INSERT INTO guest_starter_copy_choices(profile_id) VALUES(owner_id) ON CONFLICT DO NOTHING;
 END IF;
END $$;
CREATE OR REPLACE FUNCTION equipment_v1_on_clear() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM equipment_v1_grant(NEW.profile_id,NEW.node_id); RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER grant_equipment_v1 AFTER INSERT ON guest_campaign_clears
FOR EACH ROW WHEN(NEW.campaign_version='campaign.v1') EXECUTE FUNCTION equipment_v1_on_clear();
SELECT equipment_v1_grant(profile_id,node_id) FROM guest_campaign_clears
WHERE campaign_version='campaign.v1' AND NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version=7);
INSERT INTO schema_migrations(version) VALUES(7) ON CONFLICT DO NOTHING;
COMMIT;
