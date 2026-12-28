BEGIN;
CREATE TABLE IF NOT EXISTS guest_profiles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS guest_sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    profile_id uuid NOT NULL REFERENCES guest_profiles(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);
CREATE INDEX IF NOT EXISTS guest_sessions_by_profile ON guest_sessions(profile_id);
-- No virtual items are granted on login. Content/awards are separate use cases.
CREATE TABLE IF NOT EXISTS guest_inventory (
    profile_id uuid NOT NULL REFERENCES guest_profiles(id) ON DELETE CASCADE,
    item_id uuid NOT NULL DEFAULT gen_random_uuid(),
    item_key text NOT NULL CHECK (length(item_key) BETWEEN 1 AND 128),
    PRIMARY KEY (profile_id, item_id)
);
INSERT INTO schema_migrations(version) VALUES (2) ON CONFLICT (version) DO NOTHING;
COMMIT;
