---
description: Политики безопасности и compliance
globs: "**/*.{go,ts,tsx,yaml,yml,tf}"
---
# Security

- No secrets in code, configs, or Dockerfiles — use env vars or vault
- All API endpoints must validate input; never trust user-supplied data
- SQL queries must use parameterized statements (no string concatenation)
- Authentication: JWT with refresh token rotation
- Authorization: RBAC with principle of least privilege
- Audit logging for all data mutations
- Dependencies: regularly scan for CVEs; pin major versions
