BEGIN;
CREATE TABLE od_tickets(
  digest text PRIMARY KEY, member uuid NOT NULL REFERENCES members,
  project text NOT NULL, kind text NOT NULL,
  issued timestamptz NOT NULL DEFAULT clock_timestamp(),
  expires timestamptz NOT NULL DEFAULT clock_timestamp()+interval '10 minutes',
  state text NOT NULL DEFAULT 'issued' CHECK (state IN ('issued','revoked','reported')),
  finished timestamptz
);
ALTER TABLE od_tickets ENABLE ROW LEVEL SECURITY;
ALTER TABLE od_tickets FORCE ROW LEVEL SECURITY;
CREATE POLICY own_ticket ON od_tickets TO od_web
 USING (member=nullif(current_setting('app.member',true),'')::uuid OR digest=current_setting('app.ticket',true))
 WITH CHECK (member=nullif(current_setting('app.member',true),'')::uuid OR digest=current_setting('app.ticket',true));
CREATE INDEX od_ticket_scope ON od_tickets(member,project,issued DESC);
GRANT SELECT,INSERT,UPDATE(state,finished) ON od_tickets TO od_web;
COMMIT;
