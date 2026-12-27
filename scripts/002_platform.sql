-- Apply once as owner, while the broker is stopped.
\set ON_ERROR_STOP on
BEGIN;
LOCK TABLE od.scope IN ACCESS EXCLUSIVE MODE;
DO $$ BEGIN IF NOT EXISTS(SELECT FROM od.scope WHERE version=1) THEN RAISE EXCEPTION 'expected identity v1'; END IF; END $$;
ALTER TABLE od.scope ADD COLUMN environment text NOT NULL DEFAULT 'unset';
UPDATE od.scope SET version=2,environment=:'environment';
ALTER TABLE od.scope ADD CHECK(environment ~ '^[a-z][a-z0-9-]{0,31}$');
DELETE FROM od.links;
CREATE TABLE od.invites(email text PRIMARY KEY, expires timestamptz NOT NULL);
GRANT SELECT,DELETE ON od.invites TO :"runtime";
UPDATE od.users SET epoch=epoch+1, allowed=false;
ALTER TABLE od.users ADD COLUMN actor text UNIQUE NOT NULL DEFAULT ('u'||substr(replace(gen_random_uuid()::text,'-',''),1,30)),
 ADD COLUMN membership text NOT NULL DEFAULT 'viewer' CHECK(membership IN ('viewer','operator','approver'));
CREATE FUNCTION od.invalidate() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF OLD.email<>NEW.email OR OLD.actor<>NEW.actor THEN RAISE EXCEPTION 'immutable identity'; END IF;
 IF OLD.allowed<>NEW.allowed OR OLD.membership<>NEW.membership OR OLD.verifier<>NEW.verifier THEN NEW.epoch:=OLD.epoch+1; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER invalidate BEFORE UPDATE ON od.users FOR EACH ROW EXECUTE FUNCTION od.invalidate();
CREATE TABLE od.broker(singleton boolean PRIMARY KEY CHECK(singleton), revision bigint NOT NULL, snapshot bytea CHECK(octet_length(snapshot)<=8388608));
INSERT INTO od.broker VALUES(true,0,NULL);
CREATE TABLE od.memory(actor text PRIMARY KEY REFERENCES od.users(actor), data bytea NOT NULL CHECK(octet_length(data)<=1048576));
CREATE TABLE od.secrets(name text PRIMARY KEY, envelope bytea NOT NULL CHECK(octet_length(envelope)<=65536));
REVOKE UPDATE(epoch) ON od.users FROM :"runtime";
GRANT SELECT,UPDATE(revision,snapshot) ON od.broker TO :"runtime";
GRANT SELECT,INSERT,UPDATE,DELETE ON od.memory TO :"runtime";
-- Separate offline provisioning role. No secret access for the web process.
GRANT USAGE ON SCHEMA od TO :"custodian";
GRANT SELECT ON od.scope TO :"custodian";
GRANT SELECT,INSERT,UPDATE,DELETE ON od.secrets TO :"custodian";
COMMIT;
