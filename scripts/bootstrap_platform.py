"""Emit an atomic psql script. Run with psql -X as the isolated database owner."""
from pathlib import Path
import re
import sys


def script(args):
    if len(args) != 9:
        raise ValueError("expected init|activate DB tenant project environment runtime custodian worker email")
    mode, db, tenant, project, env, app, keeper, worker, email = args
    if mode not in ("init", "activate") or db in ("postgres", "template0", "template1"):
        raise ValueError("not a dedicated database")
    if len({app, keeper, worker}) != 3 or not all(re.fullmatch("[a-z][a-z0-9_]{0,30}", s) for s in (db, app, keeper, worker)):
        raise ValueError("use distinct lowercase role names")
    if not all(re.fullmatch("[a-z][a-z0-9-]{0,31}", s) for s in (tenant, project, env)):
        raise ValueError("invalid scope")
    if not re.fullmatch(r"[a-z0-9][a-z0-9._+-]{0,62}@[a-z0-9][a-z0-9.-]{0,180}[.][a-z]{2,24}", email) or ".." in email:
        raise ValueError("invalid administrator email")
    sql = [r"\set ON_ERROR_STOP on", "BEGIN;", "SET LOCAL search_path=pg_catalog;",
           f"""DO $$ BEGIN
 IF current_database()<>'{db}' OR NOT pg_has_role((SELECT datdba FROM pg_database WHERE datname=current_database()),'USAGE')
 THEN RAISE EXCEPTION 'database or owner mismatch'; END IF;
 IF (SELECT count(*) FROM pg_roles WHERE rolname IN ('{app}','{keeper}','{worker}')
 AND NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls)
 AND oid NOT IN (SELECT member FROM pg_auth_members)
 AND rolname<>current_user)<>3 THEN RAISE EXCEPTION 'unexpected role privileges'; END IF;
 END $$;"""]
    if mode == "init":
        sql.extend([f"\\set {k} {v}" for k,v in zip(("tenant","project","environment","runtime","custodian","worker"),args[2:8])])
        sql.append(f"""DO $$ BEGIN
 IF EXISTS(SELECT FROM pg_namespace WHERE nspname NOT LIKE 'pg_%' AND nspname NOT IN ('information_schema','public'))
 OR EXISTS(SELECT FROM pg_class WHERE relnamespace='public'::regnamespace)
 THEN RAISE EXCEPTION 'database not empty'; END IF;
 END $$;
 REVOKE ALL ON DATABASE "{db}" FROM PUBLIC;
 REVOKE CREATE ON SCHEMA public FROM PUBLIC;
 GRANT CONNECT ON DATABASE "{db}" TO "{app}", "{keeper}", "{worker}";""")
        for file in ("001_identity","002_platform","003_access","004_worker","005_dispatch"):
            body=Path(__file__).with_name(file+".sql").read_text(encoding="utf-8")
            if body.count("BEGIN;")!=1 or body.count("COMMIT;")!=1:
                raise ValueError("migration requires manual review")
            sql.append(body.split("BEGIN;",1)[1].split("COMMIT;",1)[0])
        sql.append(f"INSERT INTO od.invites VALUES('{email}',now()+interval '1 day');")
    else:
        sql.append(f"""LOCK TABLE od.users IN ACCESS EXCLUSIVE MODE;
 DO $$ BEGIN
 IF NOT EXISTS(SELECT FROM od.scope WHERE version=5 AND tenant='{tenant}' AND project='{project}' AND environment='{env}')
 OR EXISTS(SELECT FROM od.users WHERE membership='admin' OR allowed)
 OR (SELECT count(*) FROM od.users)<>1 THEN RAISE EXCEPTION 'not initial activation'; END IF;
 UPDATE od.users SET allowed=true,membership='admin' WHERE email='{email}';
 IF NOT FOUND THEN RAISE EXCEPTION 'confirm invited address first'; END IF;
 INSERT INTO od.access_log(actor,operation,subject) SELECT actor,'bootstrap',actor FROM od.users;
 END $$;""")
    return "\n".join(sql+["COMMIT;"])


if __name__=="__main__":
    print(script(sys.argv[1:]))
