-- Fails while a user still has no sealed email: the migrator seals them first (migration 6).
ALTER TABLE users ALTER COLUMN email_hmac SET NOT NULL;
ALTER TABLE users ALTER COLUMN email_enc SET NOT NULL;
DROP INDEX IF EXISTS users_email_lower_idx;
DROP INDEX IF EXISTS users_email_idx;
ALTER TABLE users DROP COLUMN IF EXISTS email;
