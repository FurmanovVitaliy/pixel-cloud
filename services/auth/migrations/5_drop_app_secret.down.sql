-- The column comes back empty: the migrator used to fill it from the config on startup.
ALTER TABLE apps ADD COLUMN IF NOT EXISTS secret TEXT NOT NULL DEFAULT '';
