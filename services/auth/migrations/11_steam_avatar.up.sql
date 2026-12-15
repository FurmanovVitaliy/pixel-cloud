-- The avatar of the player's linked Steam account, shown before the OAuth one; empty when
-- Steam is not linked or did not give one.
ALTER TABLE users ADD COLUMN IF NOT EXISTS steam_avatar_url TEXT NOT NULL DEFAULT '';
