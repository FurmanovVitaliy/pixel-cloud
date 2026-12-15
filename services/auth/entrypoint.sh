#!/bin/sh
set -e

echo ">>> Running database migrations..."
/app/migrator -migrations-path=/app/migrations

echo ">>> Starting main app..."
exec /app/app
