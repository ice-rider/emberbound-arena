BEGIN;
CREATE TABLE IF NOT EXISTS resource_wallets (
    profile_id uuid NOT NULL REFERENCES guest_profiles(id),
    currency text NOT NULL CHECK (currency = 'coins'),
    balance bigint NOT NULL CHECK (balance >= 0),
    PRIMARY KEY (profile_id, currency)
);
CREATE TABLE IF NOT EXISTS resource_commands (
    profile_id uuid NOT NULL REFERENCES guest_profiles(id),
    command_key text NOT NULL CHECK (octet_length(command_key) BETWEEN 1 AND 128),
    kind text NOT NULL CHECK (octet_length(kind) BETWEEN 1 AND 64),
    version integer NOT NULL CHECK (version > 0),
    intent_hash bytea NOT NULL CHECK (octet_length(intent_hash) = 32),
    -- Preserve exact response bytes (including 64-bit integer representation).
    result bytea NOT NULL CHECK (octet_length(result) BETWEEN 1 AND 262144),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (profile_id, command_key)
);
CREATE TABLE IF NOT EXISTS resource_lines (
    profile_id uuid NOT NULL,
    command_key text NOT NULL,
    line_no integer NOT NULL CHECK (line_no > 0),
    currency text NOT NULL,
    delta bigint NOT NULL CHECK (delta <> 0),
    balance_after bigint NOT NULL CHECK (balance_after >= 0),
    reason text NOT NULL CHECK (octet_length(reason) BETWEEN 1 AND 128),
    PRIMARY KEY (profile_id, command_key, line_no),
    FOREIGN KEY (profile_id, currency) REFERENCES resource_wallets(profile_id, currency),
    -- The complete result is inserted after the feature callback succeeds.
    FOREIGN KEY (profile_id, command_key) REFERENCES resource_commands(profile_id, command_key)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE OR REPLACE FUNCTION reject_resource_history_change() RETURNS trigger
LANGUAGE plpgsql AS $$ BEGIN
    RAISE EXCEPTION 'resource history is append-only' USING ERRCODE = '55000';
END $$;
CREATE OR REPLACE TRIGGER resource_commands_append_only BEFORE UPDATE OR DELETE OR TRUNCATE
ON resource_commands FOR EACH STATEMENT EXECUTE FUNCTION reject_resource_history_change();
CREATE OR REPLACE TRIGGER resource_lines_append_only BEFORE UPDATE OR DELETE OR TRUNCATE
ON resource_lines FOR EACH STATEMENT EXECUTE FUNCTION reject_resource_history_change();
INSERT INTO schema_migrations(version) VALUES (3) ON CONFLICT (version) DO NOTHING;
COMMIT;
