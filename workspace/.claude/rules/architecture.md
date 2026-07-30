---
description: Архитектурные принципы и паттерны проекта
globs: "backend/**/*.go, frontend/src/**/*.{ts,tsx}, architecture/**/*.md"
---
# Architecture

- C4 model for all architecture diagrams (Context → Containers → Components → Deploy)
- PlantUML with C4_PlantUML library as the single diagram format
- Backend: Go with chi router, repository pattern via raft-postgres-repository-sdk
- Frontend: React with Vite, Tailwind CSS, functional components
- All external integrations go through typed API clients
- Environment access only through typed-config-service
- Infrastructure-as-code with pinned versions and remote state
