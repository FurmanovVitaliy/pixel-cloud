-- The signing secret is never stored in the repository: the row is seeded with an
-- empty secret, and the migrator writes the deploy-time value from the config (app.secret)
-- right after applying the migrations.
INSERT INTO apps (id, name, secret, address)
VALUES (1, 'test', '', '127.0.0.1:3000')
ON CONFLICT DO NOTHING;
