BEGIN;
CREATE TABLE od_advice (
 member uuid NOT NULL, project uuid NOT NULL, provider text NOT NULL DEFAULT 'rules' CHECK(provider IN ('rules','qwen','gigachat','yandexgpt')),
 memory jsonb NOT NULL DEFAULT '[]',PRIMARY KEY(member,project),
 FOREIGN KEY(member,project) REFERENCES od_projects(member,id),
 CHECK(jsonb_typeof(memory)='array' AND jsonb_array_length(memory)<=10));
ALTER TABLE od_advice ENABLE ROW LEVEL SECURITY;
ALTER TABLE od_advice FORCE ROW LEVEL SECURITY;
CREATE POLICY own_advice ON od_advice TO od_web USING(member=nullif(current_setting('app.member',true),'')::uuid) WITH CHECK(member=nullif(current_setting('app.member',true),'')::uuid);
GRANT SELECT,INSERT,UPDATE(provider,memory) ON od_advice TO od_web;
COMMIT;
