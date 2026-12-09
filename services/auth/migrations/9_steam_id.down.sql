DROP INDEX IF EXISTS users_steam_id_hmac_idx;
ALTER TABLE users DROP COLUMN IF EXISTS steam_id_enc;
ALTER TABLE users DROP COLUMN IF EXISTS steam_id_hmac;
