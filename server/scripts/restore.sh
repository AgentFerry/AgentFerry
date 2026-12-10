#!/bin/sh
# Restore a backup made by scripts/backup.sh or the backup sidecar:
#   scripts/restore.sh backups/db-20261211T120000Z.dump [backups/files-...tgz]
# It stops the server, replaces the database (and the files, when given),
# and starts the server again. It asks before touching anything.
set -eu
cd "$(dirname "$0")/.."
if [ -f .env ]; then
	set -a
	. ./.env
	set +a
fi
db="${1:-}"
files="${2:-}"
if [ -z "$db" ]; then
	echo "usage: $0 backups/db-<stamp>.dump [backups/files-<stamp>.tgz]" >&2
	exit 2
fi
if [ ! -f "$db" ]; then
	echo "restore: no such dump: $db" >&2
	exit 1
fi
if [ -n "$files" ] && [ ! -f "$files" ]; then
	echo "restore: no such file archive: $files" >&2
	exit 1
fi
echo "restore: this replaces the server database${files:+ and ./data/files} with:"
echo "  $db"
[ -n "$files" ] && echo "  $files"
printf 'type "restore" to continue: '
read -r answer
if [ "$answer" != "restore" ]; then
	echo "restore: stopped, nothing was changed"
	exit 1
fi
docker compose stop server backup caddy 2>/dev/null || true
docker compose up -d postgres
echo "restore: database"
docker compose exec -T postgres pg_restore -U agentferry -d agentferry --clean --if-exists --no-owner <"$db"
if [ -n "$files" ]; then
	echo "restore: files"
	mkdir -p data/files
	tar -xzf "$files" -C data/files
fi
docker compose up -d server
echo "restore: done"
