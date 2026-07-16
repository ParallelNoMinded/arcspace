# Deploy

## 1. Docker Compose (single server)

```bash
cp .env.example .env
# fill in your API keys
docker compose up -d
```

## 2. GitLab Container Registry

CI pushes to `registry.gitlab.raftds.com/architects/arcspace` on every push.
Tags: `latest` (main only), `$CI_COMMIT_SHORT_SHA`.

## 3. Kubernetes (on-prem)

```bash
# 1. Fill secrets
kubectl edit secret -n arcspace arcspace-secrets

# 2. Apply
kubectl apply -k deploy/

# 3. Update ingress host
kubectl edit ingress -n arcspace arcspace
```
