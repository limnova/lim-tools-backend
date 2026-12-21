-- +goose Up
-- One row starts as an invitation and becomes an access grant on redemption.
CREATE TABLE project_shares (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id  bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    label       text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 40),
    role        text NOT NULL CHECK (role IN ('viewer','editor')),
    token_hash  bytea UNIQUE CHECK (octet_length(token_hash) = 32),
    expires_at  timestamptz NOT NULL DEFAULT (now() + interval '7 days'),
    user_id     text,
    accepted_at timestamptz,
    UNIQUE (project_id, user_id),
    CHECK ((token_hash IS NOT NULL AND user_id IS NULL AND accepted_at IS NULL)
        OR (token_hash IS NULL AND user_id IS NOT NULL AND accepted_at IS NOT NULL))
);

CREATE INDEX project_shares_member ON project_shares (user_id, project_id)
    WHERE user_id IS NOT NULL;

-- +goose Down
DROP TABLE project_shares;
