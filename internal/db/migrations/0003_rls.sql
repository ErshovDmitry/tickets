DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'ticket_app') THEN
        CREATE ROLE ticket_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
END
$$;

ALTER ROLE ticket_app SET row_security = on;

GRANT USAGE ON SCHEMA ticket TO ticket_app;
GRANT USAGE ON SCHEMA public TO ticket_app;

GRANT SELECT, INSERT, UPDATE ON ticket.projects, ticket.tickets, ticket.ticket_ownership,
    ticket.ticket_user_grants, ticket.ticket_group_grants, ticket.ticket_section_locks,
    ticket.groups, ticket.group_members, ticket.env_meta TO ticket_app;

GRANT SELECT (id, login, display_name, role, disabled, access_epoch, created_at, updated_at)
    ON ticket.users TO ticket_app;
GRANT INSERT, UPDATE ON ticket.users TO ticket_app;

GRANT SELECT ON ticket.schema_migrations TO ticket_app;

GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA ticket TO ticket_app;
ALTER DEFAULT PRIVILEGES FOR ROLE ticket_owner IN SCHEMA ticket
    GRANT USAGE, SELECT ON SEQUENCES TO ticket_app;

CREATE OR REPLACE FUNCTION ticket.app_user_id() RETURNS bigint
    LANGUAGE sql STABLE
    SET search_path = ticket, pg_catalog
AS $$
    SELECT CASE
        WHEN current_setting('app.user_id', true) ~ '^[0-9]+$'
            THEN current_setting('app.user_id', true)::bigint
    END
$$;

CREATE OR REPLACE FUNCTION ticket.app_is_admin() RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path = ticket, pg_catalog
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM ticket.users u
        WHERE u.id = ticket.app_user_id()
          AND u.role = 'admin'
          AND NOT u.disabled
    )
$$;

CREATE OR REPLACE FUNCTION ticket.app_resolve_principal(p_login text)
    RETURNS TABLE(user_id bigint, user_role text)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path = ticket, pg_catalog
AS $$
    SELECT u.id, u.role
    FROM ticket.users u
    WHERE lower(u.login) = lower(p_login)
      AND NOT u.disabled
$$;

CREATE OR REPLACE FUNCTION ticket.app_can_read(n bigint) RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path = ticket, pg_catalog
AS $$
    SELECT ticket.app_is_admin()
        OR EXISTS (
            SELECT 1 FROM ticket.tickets t
            WHERE t.number = n AND t.owner_user_id = ticket.app_user_id()
        )
        OR EXISTS (
            SELECT 1 FROM ticket.ticket_user_grants g
            WHERE g.ticket_number = n AND g.user_id = ticket.app_user_id()
        )
        OR EXISTS (
            SELECT 1 FROM ticket.ticket_group_grants gg
            JOIN ticket.group_members gm ON gm.group_id = gg.group_id
            WHERE gg.ticket_number = n AND gm.user_id = ticket.app_user_id()
        )
$$;

CREATE OR REPLACE FUNCTION ticket.app_can_write(n bigint) RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path = ticket, pg_catalog
AS $$
    SELECT ticket.app_can_read(n)
        AND EXISTS (
            SELECT 1 FROM ticket.tickets t
            WHERE t.number = n AND t.state <> 'deleted'
        )
$$;

REVOKE ALL ON FUNCTION ticket.app_user_id() FROM PUBLIC;
REVOKE ALL ON FUNCTION ticket.app_is_admin() FROM PUBLIC;
REVOKE ALL ON FUNCTION ticket.app_resolve_principal(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION ticket.app_can_read(bigint) FROM PUBLIC;
REVOKE ALL ON FUNCTION ticket.app_can_write(bigint) FROM PUBLIC;

GRANT EXECUTE ON FUNCTION ticket.app_user_id() TO ticket_app;
GRANT EXECUTE ON FUNCTION ticket.app_is_admin() TO ticket_app;
GRANT EXECUTE ON FUNCTION ticket.app_resolve_principal(text) TO ticket_app;
GRANT EXECUTE ON FUNCTION ticket.app_can_read(bigint) TO ticket_app;
GRANT EXECUTE ON FUNCTION ticket.app_can_write(bigint) TO ticket_app;

ALTER TABLE ticket.tickets ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket.ticket_user_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket.ticket_group_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket.ticket_ownership ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket.ticket_section_locks ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket.users ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket.groups ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket.group_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket.projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket.env_meta ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tickets_select ON ticket.tickets;
CREATE POLICY tickets_select ON ticket.tickets FOR SELECT TO ticket_app
    USING (ticket.app_can_read(number));
DROP POLICY IF EXISTS tickets_insert ON ticket.tickets;
CREATE POLICY tickets_insert ON ticket.tickets FOR INSERT TO ticket_app
    WITH CHECK (state = 'main' AND (ticket.app_is_admin() OR owner_user_id = ticket.app_user_id()));
DROP POLICY IF EXISTS tickets_update ON ticket.tickets;
CREATE POLICY tickets_update ON ticket.tickets FOR UPDATE TO ticket_app
    USING (ticket.app_can_write(number))
    WITH CHECK (ticket.app_can_write(number));

DROP POLICY IF EXISTS ticket_user_grants_select ON ticket.ticket_user_grants;
CREATE POLICY ticket_user_grants_select ON ticket.ticket_user_grants FOR SELECT TO ticket_app
    USING (ticket.app_can_read(ticket_number));
DROP POLICY IF EXISTS ticket_user_grants_insert ON ticket.ticket_user_grants;
CREATE POLICY ticket_user_grants_insert ON ticket.ticket_user_grants FOR INSERT TO ticket_app
    WITH CHECK (ticket.app_is_admin() OR ticket.app_can_write(ticket_number));
DROP POLICY IF EXISTS ticket_user_grants_update ON ticket.ticket_user_grants;
CREATE POLICY ticket_user_grants_update ON ticket.ticket_user_grants FOR UPDATE TO ticket_app
    USING (ticket.app_is_admin() OR ticket.app_can_write(ticket_number))
    WITH CHECK (ticket.app_is_admin() OR ticket.app_can_write(ticket_number));

DROP POLICY IF EXISTS ticket_group_grants_select ON ticket.ticket_group_grants;
CREATE POLICY ticket_group_grants_select ON ticket.ticket_group_grants FOR SELECT TO ticket_app
    USING (ticket.app_can_read(ticket_number));
DROP POLICY IF EXISTS ticket_group_grants_insert ON ticket.ticket_group_grants;
CREATE POLICY ticket_group_grants_insert ON ticket.ticket_group_grants FOR INSERT TO ticket_app
    WITH CHECK (ticket.app_is_admin() OR ticket.app_can_write(ticket_number));
DROP POLICY IF EXISTS ticket_group_grants_update ON ticket.ticket_group_grants;
CREATE POLICY ticket_group_grants_update ON ticket.ticket_group_grants FOR UPDATE TO ticket_app
    USING (ticket.app_is_admin() OR ticket.app_can_write(ticket_number))
    WITH CHECK (ticket.app_is_admin() OR ticket.app_can_write(ticket_number));

DROP POLICY IF EXISTS ticket_ownership_select ON ticket.ticket_ownership;
CREATE POLICY ticket_ownership_select ON ticket.ticket_ownership FOR SELECT TO ticket_app
    USING (ticket.app_can_read(ticket_number));
DROP POLICY IF EXISTS ticket_ownership_insert ON ticket.ticket_ownership;
CREATE POLICY ticket_ownership_insert ON ticket.ticket_ownership FOR INSERT TO ticket_app
    WITH CHECK (ticket.app_is_admin() OR ticket.app_can_write(ticket_number));
DROP POLICY IF EXISTS ticket_ownership_update ON ticket.ticket_ownership;
CREATE POLICY ticket_ownership_update ON ticket.ticket_ownership FOR UPDATE TO ticket_app
    USING (ticket.app_is_admin() OR ticket.app_can_write(ticket_number))
    WITH CHECK (ticket.app_is_admin() OR ticket.app_can_write(ticket_number));

DROP POLICY IF EXISTS ticket_section_locks_select ON ticket.ticket_section_locks;
CREATE POLICY ticket_section_locks_select ON ticket.ticket_section_locks FOR SELECT TO ticket_app
    USING (ticket.app_can_read(ticket_number));
DROP POLICY IF EXISTS ticket_section_locks_insert ON ticket.ticket_section_locks;
CREATE POLICY ticket_section_locks_insert ON ticket.ticket_section_locks FOR INSERT TO ticket_app
    WITH CHECK (ticket.app_is_admin() OR ticket.app_can_write(ticket_number));
DROP POLICY IF EXISTS ticket_section_locks_update ON ticket.ticket_section_locks;
CREATE POLICY ticket_section_locks_update ON ticket.ticket_section_locks FOR UPDATE TO ticket_app
    USING (ticket.app_is_admin() OR ticket.app_can_write(ticket_number))
    WITH CHECK (ticket.app_is_admin() OR ticket.app_can_write(ticket_number));

DROP POLICY IF EXISTS users_select ON ticket.users;
CREATE POLICY users_select ON ticket.users FOR SELECT TO ticket_app
    USING (ticket.app_user_id() IS NOT NULL);
DROP POLICY IF EXISTS users_insert ON ticket.users;
CREATE POLICY users_insert ON ticket.users FOR INSERT TO ticket_app
    WITH CHECK (ticket.app_is_admin());
DROP POLICY IF EXISTS users_update ON ticket.users;
CREATE POLICY users_update ON ticket.users FOR UPDATE TO ticket_app
    USING (ticket.app_is_admin())
    WITH CHECK (ticket.app_is_admin());

DROP POLICY IF EXISTS groups_select ON ticket.groups;
CREATE POLICY groups_select ON ticket.groups FOR SELECT TO ticket_app
    USING (ticket.app_user_id() IS NOT NULL);
DROP POLICY IF EXISTS groups_insert ON ticket.groups;
CREATE POLICY groups_insert ON ticket.groups FOR INSERT TO ticket_app
    WITH CHECK (ticket.app_is_admin());
DROP POLICY IF EXISTS groups_update ON ticket.groups;
CREATE POLICY groups_update ON ticket.groups FOR UPDATE TO ticket_app
    USING (ticket.app_is_admin())
    WITH CHECK (ticket.app_is_admin());

DROP POLICY IF EXISTS group_members_select ON ticket.group_members;
CREATE POLICY group_members_select ON ticket.group_members FOR SELECT TO ticket_app
    USING (ticket.app_user_id() IS NOT NULL);
DROP POLICY IF EXISTS group_members_insert ON ticket.group_members;
CREATE POLICY group_members_insert ON ticket.group_members FOR INSERT TO ticket_app
    WITH CHECK (ticket.app_is_admin());
DROP POLICY IF EXISTS group_members_update ON ticket.group_members;
CREATE POLICY group_members_update ON ticket.group_members FOR UPDATE TO ticket_app
    USING (ticket.app_is_admin())
    WITH CHECK (ticket.app_is_admin());

DROP POLICY IF EXISTS projects_select ON ticket.projects;
CREATE POLICY projects_select ON ticket.projects FOR SELECT TO ticket_app
    USING (ticket.app_user_id() IS NOT NULL);
DROP POLICY IF EXISTS projects_insert ON ticket.projects;
CREATE POLICY projects_insert ON ticket.projects FOR INSERT TO ticket_app
    WITH CHECK (ticket.app_is_admin());
DROP POLICY IF EXISTS projects_update ON ticket.projects;
CREATE POLICY projects_update ON ticket.projects FOR UPDATE TO ticket_app
    USING (ticket.app_is_admin())
    WITH CHECK (ticket.app_is_admin());

DROP POLICY IF EXISTS env_meta_select ON ticket.env_meta;
CREATE POLICY env_meta_select ON ticket.env_meta FOR SELECT TO ticket_app
    USING (true);
DROP POLICY IF EXISTS env_meta_insert ON ticket.env_meta;
CREATE POLICY env_meta_insert ON ticket.env_meta FOR INSERT TO ticket_app
    WITH CHECK (ticket.app_is_admin());
DROP POLICY IF EXISTS env_meta_update ON ticket.env_meta;
CREATE POLICY env_meta_update ON ticket.env_meta FOR UPDATE TO ticket_app
    USING (ticket.app_is_admin())
    WITH CHECK (ticket.app_is_admin());
