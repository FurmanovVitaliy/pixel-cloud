-- What was forgotten does not come back; only the columns do.
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_login TIMESTAMPTZ;
ALTER TABLE invites ADD COLUMN IF NOT EXISTS used_by INTEGER REFERENCES users (id) ON DELETE SET NULL;
ALTER TABLE invites ADD COLUMN IF NOT EXISTS used_at TIMESTAMPTZ;
