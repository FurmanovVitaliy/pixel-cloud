-- The recovery file is checked by the hub against the player's keys: a hash of it here
-- could be replaced by anyone with the password.
ALTER TABLE users DROP COLUMN IF EXISTS recovery_hash;
