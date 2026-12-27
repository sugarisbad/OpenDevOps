BEGIN;
ALTER TABLE members ADD COLUMN credential_epoch bigint NOT NULL DEFAULT 0;
GRANT UPDATE(credential_epoch) ON members TO od_web;
CREATE TABLE od_links (
 project uuid PRIMARY KEY, owner_id uuid NOT NULL, reviewer uuid REFERENCES members,
 grant_hash text UNIQUE, public_key text UNIQUE, expires timestamptz NOT NULL,
 owner_epoch bigint NOT NULL, reviewer_epoch bigint,
 stamp bigint NOT NULL DEFAULT 0, last_seen timestamptz, job jsonb NOT NULL DEFAULT '{}',
 FOREIGN KEY(owner_id,project) REFERENCES od_projects(member,id),
 CHECK(reviewer IS DISTINCT FROM owner_id)
);
ALTER TABLE od_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE od_links FORCE ROW LEVEL SECURITY;
CREATE POLICY scoped_link ON od_links TO od_web USING (
 owner_id::text=current_setting('app.member',true) OR reviewer::text=current_setting('app.member',true)
 OR grant_hash=current_setting('app.pair',true) OR public_key=current_setting('app.device',true)
) WITH CHECK (owner_id::text=current_setting('app.member',true) OR reviewer::text=current_setting('app.member',true) OR public_key=current_setting('app.device',true));
GRANT SELECT,INSERT,UPDATE(reviewer,grant_hash,public_key,expires,owner_epoch,reviewer_epoch,stamp,last_seen,job) ON od_links TO od_web;
CREATE TABLE od_link_events (
 owner_id uuid NOT NULL,project uuid NOT NULL,at timestamptz NOT NULL DEFAULT clock_timestamp(),actor text NOT NULL,event text NOT NULL,manifest text NOT NULL,
 FOREIGN KEY(owner_id,project) REFERENCES od_projects(member,id)
);
CREATE INDEX od_link_events_project ON od_link_events(owner_id,project,at DESC);
ALTER TABLE od_link_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE od_link_events FORCE ROW LEVEL SECURITY;
CREATE POLICY owner_events ON od_link_events TO od_web USING(owner_id::text=current_setting('app.member',true));
GRANT SELECT,INSERT ON od_link_events TO od_web;
COMMIT;
