# Claude Code CLI + FCC Proxy + ArcSpace

## Setup

```bash
# 1. Install Claude Code CLI (requires Node 18+)
npm install -g @anthropic-ai/claude-code

# 2. Verify installation
claude --version

# 3. Configure Claude Code to use FCC proxy
claude config set --global proxyUrl http://localhost:4321/api/fcc/chat
```

## How It Works

```
claude (CLI) ──HTTP──> arcspace-fcc (proxy) ──HTTP──> AI providers (NVIDIA/OpenRouter/etc.)
```

Claude Code CLI sends all requests to the FCC proxy endpoint at `http://localhost:4321/api/fcc/chat`. The proxy then routes to the configured provider chain (NVIDIA → GitHub Models → OpenRouter → Ollama).

## Usage

1. Start ArcSpace backend:
   ```bash
   cd backend
   go run ./cmd/server
   ```

2. In another terminal, run Claude Code:
   ```bash
   claude
   ```

3. Claude Code will now use ArcSpace's AI pipeline — the same models, queue, and fallback chain as the web UI.

## Environment Variables

Claude Code CLI uses these env vars (set them before starting `claude`):

- `ANTHROPIC_PROXY_URL` — alternative to `proxyUrl` config
- `CLAUDE_CODE_GLOBAL_CONFIG_PATH` — override config path

## Troubleshooting

| Symptom | Cause | Fix |
|---------|-------|-----|
| `ENOTFOUND` on proxy | ArcSpace backend not running | `cd backend && go run ./cmd/server` |
| `ECONNREFUSED` on proxy | Wrong port | Default is `4321`; check `FCC_LISTEN` env |
| `401 Unauthorized` | FCC auth required | Set `FCC_API_KEY` in `.env` and pass `Authorization: Bearer <key>` header |
| Model not found | Provider doesn't support model | Check provider config in ArcSpace UI (Агенты → Providers) |

## Advanced

To use Claude Code in headless/CI mode:

```bash
echo "your prompt" | claude --print
```

For verbose logging:

```bash
claude --verbose
```
