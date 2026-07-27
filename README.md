![ArcSpace](https://img.shields.io/badge/ArcSpace-AI%20Architect-22c55e?style=flat-square)
![Go](https://img.shields.io/badge/Go-1.25-00ADD8?style=flat-square&logo=go)
![React](https://img.shields.io/badge/React-19-61DAFB?style=flat-square&logo=react)
![License](https://img.shields.io/badge/License-MIT-green?style=flat-square)

# ArcSpace — AI-Powered System Architecture Tool

**ArcSpace** transforms natural language requirements into professional C4 architecture diagrams, WBS effort estimates, risk analysis, and presentation-ready slides — all in seconds.

Turn _"Build a voice bot with PostgreSQL and JWT auth"_ into a complete architecture with diagrams, normative task mapping, and cost estimation.

---

## ✨ Features

| Capability | Description |
|---|---|
| **C4 Diagrams** | Generate context (C1), container (C2), component (C3), deployment, sequence, ER, and API map diagrams in D2 language with ELK layout |
| **Multi-Provider AI** | Route requests across NVIDIA NIM, GitHub Models, OpenRouter, Groq, Ollama — with automatic fallback and health checking |
| **WBS Estimation** | Match architecture technologies against a normative task catalog (Supabase/PostgreSQL) with base hours, vibecoding coefficients, DOR/DOD |
| **Risk Analysis** | Identify technologies outside the normative catalog, classify as client risks, and track resolution |
| **Agent Chat** | Built-in MCP host with filesystem tools — chat with AI agents that can read files, grep code, and explore your project |
| **Anthropic-Compatible API** | Full Messages API proxy — use any OpenAI-compatible backend with Anthropic SDK clients |
| **Presentation Mode** | Auto-generated architecture review slides with summary, risks, and implementation recipe |
| **Streaming & Tool Calls** | SSE streaming for real-time responses, multi-round tool execution, MCP skill integration |

---

## 🏗 Architecture

```
┌──────────────┐     ┌──────────────────┐     ┌──────────────────┐
│   React SPA  │────▶│   Go API Server  │────▶│   AI Providers   │
│  (Vite 6 +   │     │  (net/http, pgx) │     │  (NVIDIA, Groq,  │
│  Tailwind 4) │◀────│   :8080          │◀────│   OpenRouter...) │
└──────────────┘     └──────┬───────────┘     └──────────────────┘
                            │
                    ┌───────┴────────┐
                    │   Supabase DB  │
                    │  (PostgreSQL + │
                    │   pgvector)    │
                    └────────────────┘
```

**Backend** (`/backend`): Go 1.25 with clean architecture — HTTP handlers, AI provider router, MCP host, D2 renderer, and Supabase client.

**Frontend** (`/frontend`): React 19 + TypeScript + Vite 6 + Tailwind CSS v4 — interactive diagram editor, normative task panel, agent chat interface.

**Diagrams**: All diagrams rendered server-side via [D2](https://d2lang.com/) CLI with ELK layout engine, cached and debounced on the client.

---

## 🚀 Quick Start

### Prerequisites
- Go 1.25+
- Node.js 22+
- Docker (optional, for D2 CLI)
- AI provider API key (at least one)

### One-command start
```bash
# Clone & configure
cp .env.example .env   # Add your API keys

# Start everything (docker-compose)
docker compose up -d
# Open http://localhost:8080
```

### Development (backend + frontend separately)
```bash
# Terminal 1: Backend
cd backend
go mod tidy
go run ./cmd/server        # API at :8080

# Terminal 2: Frontend
cd frontend
npm install
npm run dev                # UI at :5173 (proxies /api → :8080)
```

### Build for production
```bash
# Frontend build
cd frontend && npm run build
# Backend builds and embeds frontend automatically
cd backend && go build -o arcspace ./cmd/server
```

---

## 🔧 Configuration

Create `.env` from `.env.example`:

```env
# AI Providers (at least one required)
NVIDIA_API_KEY=nvapi-...
GITHUB_MODELS_TOKEN=ghp_...
OPENROUTER_API_KEY=sk-or-v1-...
GROQ_API_KEY=gsk_...
OLLAMA_BASE_URL=http://localhost:11434/v1

# Supabase (optional — for normative task catalog)
SUPABASE_URL=https://project.supabase.co
SUPABASE_SERVICE_ROLE_KEY=eyJ...

# Server
SERVER_PORT=8080
CORS_ORIGIN=*
```

### AI Provider Routing

| Provider | Env Key | Default Model |
|---|---|---|
| **NVIDIA NIM** | `NVIDIA_API_KEY` | `z-ai/glm-5.2` |
| **GitHub Models** | `GITHUB_MODELS_TOKEN` | `gpt-4o-mini` |
| **OpenRouter** | `OPENROUTER_API_KEY` | `openrouter/free` |
| **Ollama** | `OLLAMA_BASE_URL` | `gemma4:26b` |
| **Groq** | `GROQ_API_KEY` | `qwen/qwen3.6-27b` |

The router automatically falls back to the next healthy provider on failure.

---

## 📘 Project Structure

```
arcspace/
├── backend/                 # Go server
│   ├── cmd/server/          # Entry point + routes + MCP builtins
│   ├── internal/
│   │   ├── ai/              # AI provider router, Anthropic proxy, request queue
│   │   ├── api/             # HTTP handlers (split by domain), prompt templates
│   │   ├── config/          # Environment config
│   │   ├── d2/              # D2 → SVG rendering (CLI wrapper)
│   │   ├── db/              # Supabase client, agent sessions, vault
│   │   └── mcp/             # MCP host, skill loader, provider store
│   ├── migrations/          # PostgreSQL schema migrations
│   └── Dockerfile           # Multi-stage Docker build
│
├── frontend/                # React SPA
│   ├── src/
│   │   ├── components/      # Reusable UI components
│   │   ├── context/         # React contexts (theme)
│   │   ├── hooks/           # Custom hooks (useAnalyze, useNorms, etc.)
│   │   ├── pages/           # Route pages (Landing, Analyze, Dashboard, Agent)
│   │   ├── services/        # API client
│   │   ├── utils/           # D2 parser, layout, CSV export, logger
│   │   ├── types.ts         # TypeScript type definitions
│   │   └── App.tsx          # Root component
│   └── vite.config.ts
│
├── architecture/            # ADRs, C4 diagrams (D2 sources + PNG/SVG)
├── docs/                    # Changelog, additional docs
├── scripts/                 # Python DB utilities
├── skills/                  # MCP skill manifests
└── docker-compose.yml       # Single-service Docker stack
```

---

## 📡 API Overview

Interactive API docs available at `/api/docs` (Redoc UI).

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/api/health` | Server health |
| `GET` | `/api/ai/status` | Provider statuses |
| `POST` | `/api/analyze` | Multi-step analysis (C1→C2→Epics→Stories→Slides) |
| `POST` | `/api/re-analyze` | Regenerate with tech mappings |
| `POST` | `/api/render-d2` | Compile D2 → SVG with ELK layout |
| `POST` | `/api/diagram/{type}` | On-demand C3/deploy/sequence/ER/API |
| `GET` | `/api/normative-tasks` | List normative tasks |
| `POST` | `/api/normative-tasks/create` | Create normative task |
| `POST` | `/api/fcc/v1/messages` | Anthropic-compatible Messages API |
| `GET` | `/api/fcc/v1/models` | List available models |
| `GET` | `/api/fcc/skills` | List MCP skills |
| `GET/POST` | `/api/fcc/providers` | List/add AI providers |
| `PATCH` | `/api/fcc/providers/{name}` | Toggle provider enabled |
| `GET/POST/DELETE` | `/api/agent/sessions` | Agent chat CRUD |

Full OpenAPI spec: [`/api/openapi.yaml`](backend/cmd/server/openapi.yaml)

---

## 🧪 Testing

```bash
# Backend
cd backend
go test -v -count=1 ./...
go test -v -tags=integration ./internal/ai/   # Integration tests (needs API keys)

# Frontend (linter)
cd frontend
npm run lint                                    # tsc --noEmit
```

CI runs on every push via GitHub Actions: lint-backend, lint-frontend, test-backend, docker-build.

---

## 🛠 Tech Stack

| Layer | Technology |
|---|---|
| **Backend** | Go 1.25, `net/http`, `pgx/v5` (PostgreSQL), `go-openai` |
| **Frontend** | React 19, TypeScript 5.8, Vite 6, Tailwind CSS v4, Lucide Icons |
| **Database** | Supabase (PostgreSQL + pgvector) |
| **Diagrams** | D2 v0.7.1 + ELK layout engine |
| **AI** | Multi-provider router (NVIDIA NIM, GitHub Models, OpenRouter, Groq, Ollama) |
| **MCP** | Built-in MCP host with JSON-RPC stdio transport |
| **Deploy** | Docker, Kubernetes (air-gap optional) |

---

## 🤝 Contributing

1. Fork the repository
2. Create a feature branch: `git checkout -b feat/my-feature`
3. Commit with conventional commits: `feat:`, `fix:`, `refactor:`, `docs:`, `test:`
4. Push and open a PR

**Code style:**
- Go: `gofumpt` formatting, `go vet` clean
- TypeScript: strict mode, no `any`, no `console.log` in production code
- Russian labels in diagrams, English in code

---

## 📄 License

MIT — see [LICENSE](LICENSE).

---

**Made with** ☕️ **by architects, for architects.**
