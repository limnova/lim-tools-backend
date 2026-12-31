-- +goose Up
-- Enforce trimmed share labels consistently with projects.name.
-- Use NOT VALID + VALIDATE CONSTRAINT to avoid a long AccessExclusiveLock on existing rows.
ALTER TABLE project_shares
    ADD CONSTRAINT project_shares_label_trimmed CHECK (label = btrim(label)) NOT VALID;

ALTER TABLE project_shares
    VALIDATE CONSTRAINT project_shares_label_trimmed;

-- +goose Down
ALTER TABLE project_shares
    DROP CONSTRAINT IF EXISTS project_shares_label_trimmed;
