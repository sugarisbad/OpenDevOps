\set ON_ERROR_STOP on
BEGIN;
LOCK TABLE od.scope IN ACCESS EXCLUSIVE MODE;
DO $$ BEGIN IF NOT EXISTS(SELECT FROM od.scope WHERE version=2) THEN RAISE EXCEPTION 'expected platform v2'; END IF; END $$;
UPDATE od.scope SET version=3;
ALTER TABLE od.scope ADD COLUMN paused boolean NOT NULL DEFAULT false, ADD COLUMN generation bigint NOT NULL DEFAULT 1;
ALTER TABLE od.users DROP CONSTRAINT users_membership_check;
ALTER TABLE od.users ADD CHECK(membership IN ('viewer','operator','approver','admin'));
CREATE TABLE od.imports(actor text REFERENCES od.users(actor), record text, fingerprint text NOT NULL, PRIMARY KEY(actor,record));
GRANT SELECT,INSERT ON od.imports TO :"runtime";
CREATE TABLE od.access_log(at timestamptz NOT NULL DEFAULT now(),actor text NOT NULL,operation text NOT NULL,subject text NOT NULL);
GRANT SELECT ON od.access_log TO :"runtime";
CREATE FUNCTION od.manage(who text, expected bigint, op text, target text, choice text, rev bigint) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF NOT EXISTS(SELECT FROM od.users WHERE actor=who AND allowed AND membership='admin' AND epoch=expected FOR UPDATE)
 THEN RETURN false; END IF;
 IF op='member' AND choice IN ('operator','approver','viewer','deny') AND target<>who THEN
   UPDATE od.users SET allowed=(choice<>'deny'),membership=CASE WHEN choice='deny' THEN 'viewer' ELSE choice END
   WHERE actor=target AND epoch=rev AND membership<>'admin';
   IF NOT FOUND THEN RETURN false; END IF;
 ELSIF op='invite' AND choice='' THEN
   INSERT INTO od.invites VALUES(target,now()+interval '24 hours') ON CONFLICT(email) DO UPDATE SET expires=excluded.expires;
   target:='invitation';
 ELSIF op='scope' AND choice IN ('pause','resume') THEN
   UPDATE od.scope SET paused=(choice='pause'),generation=generation+1 WHERE generation=rev AND target=tenant||'/'||project||'/'||environment;
   IF NOT FOUND THEN RETURN false; END IF;
   UPDATE od.users SET epoch=epoch+1 WHERE membership<>'admin';
 ELSE RETURN false;
 END IF;
 INSERT INTO od.access_log(actor,operation,subject) VALUES(who,op||'/'||choice,target);
 RETURN true;
END $$;
REVOKE ALL ON FUNCTION od.manage(text,bigint,text,text,text,bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION od.manage(text,bigint,text,text,text,bigint) TO :"runtime";
COMMIT;
