-- Emails are kept as an HMAC to find a user by and sealed with AES-GCM to show: a
-- dump of the database shows no email. The keys are in the auth config. The migrator moves the
-- emails stored so far into these columns before migration 7 drops the old one.
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_hmac BYTEA;
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_enc BYTEA;
ALTER TABLE users ALTER COLUMN email DROP NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS users_email_hmac_idx ON users (email_hmac);
