-- The signing secret of access tokens lives only in the auth config: a dump or
-- a backup of the database must not be enough to mint a token.
ALTER TABLE apps DROP COLUMN IF EXISTS secret;
