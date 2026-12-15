-- The player's recovery file opens a password reset: the hub's copy of the player's
-- saves opens only with the password, which the server never sees, or with that file. The column
-- keeps a bcrypt hash of the value the file gives for logging in, never the file's secret itself.
ALTER TABLE users ADD COLUMN IF NOT EXISTS recovery_hash BYTEA;

-- password_derived: the stored hash is of the value the browser derives from the password, not of
-- the password. The accounts made before have FALSE until their next login moves them; a new one
-- is made with the value. Only a FALSE account is asked for the password itself, once.
ALTER TABLE users ADD COLUMN IF NOT EXISTS password_derived BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ALTER COLUMN password_derived SET DEFAULT TRUE;
