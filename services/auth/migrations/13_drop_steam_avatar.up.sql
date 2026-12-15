-- The Steam avatar is asked of Steam as the site shows it and kept in Redis for an hour, as the
-- games are; the database keeps none.
ALTER TABLE users DROP COLUMN IF EXISTS steam_avatar_url;
