#!/usr/bin/env bash
# Mac, local testing only. Run: bash start.sh
set -euo pipefail
cd "$(dirname "$0")"
step() { echo; echo "==> $1"; }
command -v brew >/dev/null && export PATH="$(brew --prefix)/opt/postgresql@16/bin:$PATH"

step "Checking programs"
for c in go node npm psql createdb pg_isready; do
  command -v "$c" >/dev/null || { echo "Missing: $c. Run: brew install go node postgresql@16"; exit 1; }
done

step "Checking database"
if ! pg_isready -q -h localhost; then brew services start postgresql@16; sleep 5; fi
pg_isready -h localhost || { echo "PostgreSQL is not running."; exit 1; }
psql -d shapnts -c 'select 1' >/dev/null 2>&1 || createdb shapnts
state=$(psql -d shapnts -tAc "select to_regclass('users') is not null, to_regclass('desk_alerts') is not null")
case "$state" in
  "f|f") psql -q -1 -d shapnts -v ON_ERROR_STOP=1 -f schema.sql ;;
  "t|t") ;;
  *) echo "The database is from an older copy. To erase it and start again: dropdb shapnts"; exit 1 ;;
esac
psql -q -d shapnts -v ON_ERROR_STOP=1 -f upgrade.sql
psql -q -d shapnts -v ON_ERROR_STOP=1 -f seed_dev.sql

step "Building backend (the first time takes a few minutes)"
export DATABASE_URL="postgres://$(whoami)@localhost:5432/shapnts?sslmode=disable"
export JWT_SECRET="${JWT_SECRET:-$(openssl rand -hex 32)}"
go mod tidy
go build -o sha-api .
./sha-api &
api=$!
trap 'kill $api 2>/dev/null || true' EXIT
sleep 2
kill -0 $api 2>/dev/null || { echo "The backend stopped. See the message above."; exit 1; }

step "Starting web screens (press Ctrl+C to stop everything)"
cd web
npm install
npm run dev -- --open
