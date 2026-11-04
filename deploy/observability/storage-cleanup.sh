#!/bin/sh
# One-off disk cleanup on the deploy host (run from the deploy directory).
#   sh deploy/observability/storage-cleanup.sh            # our SeaweedFS + docker
#   SEAWEED_CONTAINER=<name> SEAWEED_MASTER=<host:9333> SEAWEED_FILER=<host:8888> sh ... # another SeaweedFS (e.g. Harbor's)
#
# SeaweedFS only marks deleted data; vacuum rewrites volumes to free it.
# Stale multipart uploads (interrupted pushes) are never removed on their own.
set -eu

SEAWEED_CONTAINER=${SEAWEED_CONTAINER:-$(docker compose -f docker-compose.yml -f docker-compose.observability.yml ps -q seaweedfs)}
SEAWEED_MASTER=${SEAWEED_MASTER:-seaweedfs:9333}
SEAWEED_FILER=${SEAWEED_FILER:-seaweedfs:8888}

weed_shell() { printf '%s\n' "$@" | docker exec -i "$SEAWEED_CONTAINER" weed shell -master="$SEAWEED_MASTER" -filer="$SEAWEED_FILER"; }

echo "== SeaweedFS before"; weed_shell s3.bucket.list
weed_shell lock \
  "s3.clean.uploads -timeAgo=24h" \
  "volume.vacuum -garbageThreshold=0.01" \
  "volume.deleteEmpty -quietFor=24h -force" \
  unlock
echo "== SeaweedFS after"; weed_shell s3.bucket.list

# Images not used by any container and older than 3 days (old arcspace:<sha> tags).
echo "== docker images"; docker image prune -a -f --filter until=72h
docker builder prune -f --filter until=72h
df -h /
