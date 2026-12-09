-- The emails do not come back in the clear: they stay sealed.
ALTER TABLE users ADD COLUMN IF NOT EXISTS email VARCHAR(255);
ALTER TABLE users ALTER COLUMN email_enc DROP NOT NULL;
ALTER TABLE users ALTER COLUMN email_hmac DROP NOT NULL;
