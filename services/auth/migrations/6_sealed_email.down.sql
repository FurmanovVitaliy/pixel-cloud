DROP INDEX IF EXISTS users_email_hmac_idx;
ALTER TABLE users DROP COLUMN IF EXISTS email_enc;
ALTER TABLE users DROP COLUMN IF EXISTS email_hmac;
