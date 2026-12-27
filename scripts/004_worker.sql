\set ON_ERROR_STOP on
BEGIN;
LOCK TABLE od.scope IN ACCESS EXCLUSIVE MODE;
DO $$ BEGIN IF NOT EXISTS(SELECT FROM od.scope WHERE version=3) THEN RAISE EXCEPTION 'expected platform v3'; END IF; END $$;
UPDATE od.scope SET version=4;
-- One restricted login per disposable scope. The role has no direct table grants.
CREATE FUNCTION od.for_job(job text, binding text, statehash text, kind text, direction text) RETURNS bytea
LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT s.envelope FROM od.secrets s, od.scope p, od.broker b,
 jsonb_array_elements(convert_from(b.snapshot,'UTF8')::jsonb->'Tasks') t
 WHERE p.tenant='local' AND p.project='demo' AND p.environment='test' AND NOT p.paused
 AND s.name='lab-runner' AND t->>'id'=job AND t->>'input'=binding AND t->>'state'='queued'
 AND t->>'action'='lab-probe' AND t->>'credential_ref'=s.name
 AND t->'lab'->>'snapshot'=statehash AND t->'lab'->>'operation'=direction
 AND coalesce(t->'lab'->>'adapter','kubernetes')=kind
 AND (t->>'deadline')::timestamptz>clock_timestamp()+interval '10 seconds'
$$;
REVOKE ALL ON FUNCTION od.for_job(text,text,text,text,text) FROM PUBLIC;
GRANT USAGE ON SCHEMA od TO :"worker";
GRANT EXECUTE ON FUNCTION od.for_job(text,text,text,text,text) TO :"worker";
COMMIT;
