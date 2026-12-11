#!/bin/sh
# One backup, now, into ./backups beside docker-compose.yml: the database as a
# custom-format dump and ./data/files as a tar. Run from anywhere:
#   scripts/backup.sh
# The backup sidecar (profile standard/full) does the same on a schedule.
set -eu
cd "$(dirname "$0")/.."
if [ -f .env ]; then
	set -a
	. ./.env
	set +a
fi
ts="$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p backups
echo "backup: db -> backups/db-$ts.dump"
docker compose exec -T postgres pg_dump -U agentferry -d agentferry --format=custom >"backups/db-$ts.dump.part"
mv "backups/db-$ts.dump.part" "backups/db-$ts.dump"
if [ -d data/files ]; then
	echo "backup: files -> backups/files-$ts.tgz"
	tar -czf "backups/files-$ts.tgz.part" -C data/files .
	mv "backups/files-$ts.tgz.part" "backups/files-$ts.tgz"
fi
echo "backup: done"
