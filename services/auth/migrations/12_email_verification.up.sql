-- The site confirms a new account's email with an emailed code, and resets a forgotten password
-- with an emailed link. The accounts made before keep working: they count as confirmed.
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified_at TIMESTAMPTZ;
UPDATE users SET email_verified_at = now() WHERE email_verified_at IS NULL;

-- The codes and links sent; only the hash of each is kept. The newest of a kind is the one that
-- works, and the rows of the last hour count the emails sent, for the limits.
CREATE TABLE IF NOT EXISTS email_tokens (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('verify', 'reset')),
    hash       BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    attempts   INT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS email_tokens_user_kind ON email_tokens (user_id, kind, created_at DESC);
