-- A player links their Steam account to play their own Steam games. The Steam id is
-- kept like the email: an HMAC to keep one account per Steam id, and the id sealed
-- with AES-GCM, so a dump of the database does not tie the players to their Steam profiles.
ALTER TABLE users ADD COLUMN IF NOT EXISTS steam_id_hmac BYTEA;
ALTER TABLE users ADD COLUMN IF NOT EXISTS steam_id_enc BYTEA;
CREATE UNIQUE INDEX IF NOT EXISTS users_steam_id_hmac_idx ON users (steam_id_hmac);
