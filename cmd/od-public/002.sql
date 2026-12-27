BEGIN;
CREATE TABLE od_projects(member uuid NOT NULL REFERENCES members,id uuid DEFAULT gen_random_uuid(),name text NOT NULL CHECK(name ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$'),PRIMARY KEY(member,id),UNIQUE(member,name));
ALTER TABLE od_projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE od_projects FORCE ROW LEVEL SECURITY;
CREATE POLICY own_project ON od_projects TO od_web USING(member=nullif(current_setting('app.member',true),'')::uuid) WITH CHECK(member=nullif(current_setting('app.member',true),'')::uuid);
GRANT SELECT,INSERT ON od_projects TO od_web;
CREATE INDEX od_reports_scope ON reports(member,(coalesce(result->>'project','')),created DESC);
COMMIT;
