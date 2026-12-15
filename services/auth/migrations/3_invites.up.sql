-- Accounts are created only with an invite. The code itself is never stored: only
-- its SHA-256 hash. An invite is used once, by the account created with it.
CREATE TABLE IF NOT EXISTS invites
(
    id          SERIAL PRIMARY KEY,
    code_hash   BYTEA NOT NULL UNIQUE,
    role        SMALLINT NOT NULL DEFAULT 0,
    created_by  INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_by     INTEGER REFERENCES users (id) ON DELETE SET NULL,
    used_at     TIMESTAMPTZ
);
