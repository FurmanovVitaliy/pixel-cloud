-- The database keeps no more than it needs: not when a user last logged in, and
-- not who invited whom. An invite is deleted when it is used; those used so far go now.
ALTER TABLE users DROP COLUMN IF EXISTS last_login;
DELETE FROM invites WHERE used_at IS NOT NULL;
ALTER TABLE invites DROP COLUMN IF EXISTS used_by;
ALTER TABLE invites DROP COLUMN IF EXISTS used_at;
