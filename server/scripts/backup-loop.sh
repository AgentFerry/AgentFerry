#!/bin/sh
# The backup sidecar's loop (profile standard/full): a custom-format database
# dump and a tar of the files it points at, into ./backups, then prune.
# Values come from docker-compose.yml; every step is logged with a timestamp.
set -eu

keep_days="${AGENTFERRY_BACKUP_KEEP_DAYS:-14}"
every="${AGENTFERRY_BACKUP_SECONDS:-86400}"
mkdir -p /backups

while :; do
	now="$(date -u +%Y%m%dT%H%M%SZ)"
	echo "$(date -u +%FT%TZ) backup: db -> /backups/db-$now.dump"
	if ! pg_dump --format=custom --file="/backups/db-$now.dump.part"; then
		echo "$(date -u +%FT%TZ) backup: pg_dump failed, leaving the partial file for inspection"
		rm -f "/backups/db-$now.dump.part"
	else
		mv "/backups/db-$now.dump.part" "/backups/db-$now.dump"
	fi
	echo "$(date -u +%FT%TZ) backup: files -> /backups/files-$now.tgz"
	if ! tar -czf "/backups/files-$now.tgz.part" -C /data .; then
		echo "$(date -u +%FT%TZ) backup: tar failed"
		rm -f "/backups/files-$now.tgz.part"
	else
		mv "/backups/files-$now.tgz.part" "/backups/files-$now.tgz"
	fi
	find /backups -type f \( -name 'db-*.dump' -o -name 'files-*.tgz' \) \
		-mtime +"$keep_days" -print -delete
	echo "$(date -u +%FT%TZ) backup: done; next in ${every}s"
	sleep "$every"
done
