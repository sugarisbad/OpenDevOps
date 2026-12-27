\set ON_ERROR_STOP on
BEGIN;
LOCK TABLE od.scope IN ACCESS EXCLUSIVE MODE;
DO $$ BEGIN IF NOT EXISTS(SELECT FROM od.scope WHERE version=4) THEN RAISE EXCEPTION 'expected platform v4'; END IF; END $$;
UPDATE od.scope SET version=5;
CREATE FUNCTION od.match_plan(plan jsonb) RETURNS TABLE(job text,binding text)
LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT t->>'id',t->>'input' FROM od.scope p,od.broker b,
 jsonb_array_elements(convert_from(b.snapshot,'UTF8')::jsonb->'Tasks') t
 WHERE p.tenant='local' AND p.project='demo' AND p.environment='test' AND NOT p.paused
 AND t->>'state'='queued' AND t->>'action'='lab-probe' AND t->>'credential_ref'='lab-runner'
 AND t->'lab'=plan AND (t->>'deadline')::timestamptz>clock_timestamp()+interval '15 seconds'
 LIMIT 2
$$;
REVOKE ALL ON FUNCTION od.match_plan(jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION od.match_plan(jsonb) TO :"worker";
COMMIT;
