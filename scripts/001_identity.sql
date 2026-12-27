-- psql -v tenant=... -v project=... -v runtime=... -f scripts/001_identity.sql
\set ON_ERROR_STOP on
BEGIN;
CREATE SCHEMA od;
REVOKE ALL ON SCHEMA od FROM PUBLIC;
CREATE TABLE od.scope(singleton boolean PRIMARY KEY CHECK(singleton), version int NOT NULL, tenant text NOT NULL, project text NOT NULL);
INSERT INTO od.scope VALUES(true,1,:'tenant',:'project');
CREATE TABLE od.users(email text PRIMARY KEY, salt bytea NOT NULL CHECK(octet_length(salt)=16), verifier bytea NOT NULL CHECK(octet_length(verifier)=32), epoch bigint NOT NULL DEFAULT 1, allowed boolean NOT NULL DEFAULT false);
CREATE TABLE od.links(email text PRIMARY KEY, hash text UNIQUE NOT NULL, purpose text NOT NULL CHECK(purpose IN ('register','reset')), issued timestamptz NOT NULL DEFAULT now());
CREATE TABLE od.limits(bucket text PRIMARY KEY, start_at timestamptz NOT NULL DEFAULT now(), attempts int NOT NULL DEFAULT 1);
GRANT USAGE ON SCHEMA od TO :"runtime";
GRANT SELECT ON od.scope,od.users TO :"runtime";
GRANT INSERT(email,salt,verifier),UPDATE(salt,verifier,epoch) ON od.users TO :"runtime";
GRANT SELECT,INSERT,UPDATE,DELETE ON od.links,od.limits TO :"runtime";
COMMIT;
