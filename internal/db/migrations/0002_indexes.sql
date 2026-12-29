CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;

ALTER TABLE ticket.tickets
    ADD COLUMN IF NOT EXISTS search_tsv tsvector
    GENERATED ALWAYS AS (to_tsvector('russian', page)) STORED;

CREATE INDEX IF NOT EXISTS tickets_search_tsv_gin
    ON ticket.tickets USING gin (search_tsv);

CREATE INDEX IF NOT EXISTS tickets_page_trgm_gin
    ON ticket.tickets USING gin (page gin_trgm_ops);

CREATE INDEX IF NOT EXISTS tickets_state_number_idx
    ON ticket.tickets (state, number);

CREATE INDEX IF NOT EXISTS tickets_project_number_idx
    ON ticket.tickets (project_id, number);

CREATE INDEX IF NOT EXISTS tickets_owner_number_idx
    ON ticket.tickets (owner_user_id, number);

CREATE INDEX IF NOT EXISTS tickets_status_number_idx
    ON ticket.tickets (status, number);

CREATE INDEX IF NOT EXISTS group_members_user_idx
    ON ticket.group_members (user_id, group_id);

CREATE INDEX IF NOT EXISTS ticket_user_grants_user_idx
    ON ticket.ticket_user_grants (user_id);

CREATE INDEX IF NOT EXISTS ticket_group_grants_group_idx
    ON ticket.ticket_group_grants (group_id);
