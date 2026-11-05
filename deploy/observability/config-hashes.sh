#!/bin/sh
# Prints OBS_HASH_<SERVICE>=<hash> for the labels in docker-compose.observability.yml.
# docker compose recreates a container when its labels change, but not when a
# bind-mounted config file changes, and these services read config only at start.
# Deploy appends the output to .env (pre_deploy_script in .gitlab-ci.yml).
set -eu
cd "$(dirname "$0")"

h() { cat "$@" | sha256sum | cut -c1-12; }

echo "OBS_HASH_SEAWEEDFS=$(h seaweedfs-s3.json)"
echo "OBS_HASH_OTEL_COLLECTOR=$(h otel-collector.yaml)"
echo "OBS_HASH_LOKI=$(h loki.yaml)"
echo "OBS_HASH_TEMPO=$(h tempo.yaml)"
echo "OBS_HASH_PROMETHEUS=$(h prometheus.yml)"
echo "OBS_HASH_ENVOY=$(h envoy.yaml)"
echo "OBS_HASH_PHOENIX_RETENTION=$(h phoenix-retention.py)"
# Dashboards are re-read by the file provider on its own; datasources need a restart.
echo "OBS_HASH_GRAFANA=$(h $(find grafana/provisioning -type f | LC_ALL=C sort))"
