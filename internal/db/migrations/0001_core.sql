CREATE SCHEMA IF NOT EXISTS ticket;

CREATE TABLE IF NOT EXISTS ticket.env_meta (
    id boolean PRIMARY KEY DEFAULT true CHECK (id),
    label text NOT NULL CHECK (label IN ('PROD', 'TEST')),
    set_at timestamptz NOT NULL DEFAULT now(),
    set_by text
);

CREATE TABLE IF NOT EXISTS ticket.users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    login text NOT NULL,
    display_name text NOT NULL,
    role text NOT NULL CHECK (role IN ('admin', 'user')),
    disabled boolean NOT NULL DEFAULT false,
    password_hash text,
    temp_password_hash text,
    temp_password_expires_at timestamptz,
    access_epoch bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- WHY: case-insensitive login uniqueness uses an expression index, not table UNIQUE.
CREATE UNIQUE INDEX IF NOT EXISTS users_login_lower_key
    ON ticket.users (lower(login));

CREATE TABLE IF NOT EXISTS ticket.groups (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS groups_name_lower_key
    ON ticket.groups (lower(name));

CREATE TABLE IF NOT EXISTS ticket.group_members (
    group_id bigint NOT NULL REFERENCES ticket.groups ON DELETE CASCADE,
    user_id bigint NOT NULL REFERENCES ticket.users ON DELETE CASCADE,
    added_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, user_id)
);

CREATE TABLE IF NOT EXISTS ticket.projects (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- WHY: bigint sequence without MAXVALUE 9999 (DB mode is not capped at 4-digit numbers); CACHE 1 avoids gaps on rollback.
CREATE SEQUENCE IF NOT EXISTS ticket.ticket_number_seq AS bigint
    START WITH 1 INCREMENT BY 1 CACHE 1;

CREATE TABLE IF NOT EXISTS ticket.tickets (
    number bigint PRIMARY KEY DEFAULT nextval('ticket.ticket_number_seq'),
    -- WHY: page stores exact markdown bytes; derived filter columns are maintained by the app.
    -- WHY: created_at comes from ticket frontmatter on insert, so it has no DB default.
    page text NOT NULL,
    state text NOT NULL CHECK (state IN ('main', 'archive', 'deleted')),
    status text NOT NULL CHECK (status IN ('open', 'wip', 'done', 'closed', 'deleted')),
    type text CHECK (type IN ('BUG', 'OPS', 'TD', 'ENH')),
    priority text CHECK (priority IN ('low', 'normal', 'high')),
    title text NOT NULL,
    project_id bigint REFERENCES ticket.projects,
    who text,
    created_at timestamptz,
    owner_user_id bigint NOT NULL REFERENCES ticket.users,
    version bigint NOT NULL DEFAULT 1,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((state = 'deleted') = (status = 'deleted'))
);

CREATE TABLE IF NOT EXISTS ticket.ticket_ownership (
    ticket_number bigint PRIMARY KEY REFERENCES ticket.tickets ON DELETE CASCADE,
    owner_user_id bigint NOT NULL REFERENCES ticket.users,
    lease_until timestamptz NOT NULL,
    page_version bigint NOT NULL,
    acquired_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS ticket.ticket_section_locks (
    ticket_number bigint REFERENCES ticket.tickets ON DELETE CASCADE,
    section text NOT NULL CHECK (
        section IN ('summary', 'details', 'user-comments', 'comments', 'journal')
    ),
    owner_user_id bigint NOT NULL REFERENCES ticket.users,
    lease_until timestamptz NOT NULL,
    PRIMARY KEY (ticket_number, section)
);

CREATE TABLE IF NOT EXISTS ticket.ticket_user_grants (
    ticket_number bigint REFERENCES ticket.tickets ON DELETE CASCADE,
    user_id bigint REFERENCES ticket.users ON DELETE CASCADE,
    granted_by bigint REFERENCES ticket.users,
    granted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_number, user_id)
);

CREATE TABLE IF NOT EXISTS ticket.ticket_group_grants (
    ticket_number bigint REFERENCES ticket.tickets ON DELETE CASCADE,
    group_id bigint REFERENCES ticket.groups ON DELETE CASCADE,
    granted_by bigint REFERENCES ticket.users,
    granted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_number, group_id)
);
