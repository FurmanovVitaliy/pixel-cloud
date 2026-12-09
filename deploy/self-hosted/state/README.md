# Self-hosted runtime state

This directory holds generated or user-supplied runtime files (gitignored except this guide and empty placeholders):

- `tls/` — mTLS and HTTPS certificates (`ca.pem`, `cert.pem`, `key.pem`, `auth.{pem,key}`, `hub.{pem,key}`, `gateway.{pem,key}`). If you leave this empty, `setup.sh` generates a local CA and certificates via `mkcert`.
- `geoip/` — optional `GeoLite2-City.mmdb` (copied here automatically if `GEOIP_DB_PATH` is set in `.env`).
- `config/`, `data/`, `frontend/`, `bin/`, `games/`, `station/` — created by `setup.sh` and Docker Compose.
