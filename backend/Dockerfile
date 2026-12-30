# Defaults point at upstream; CI overrides them with the mirrors.raftds.com proxy.
ARG DOCKERHUB_REGISTRY=docker.io

# ===== Stage 1: Build frontend =====
FROM ${DOCKERHUB_REGISTRY}/library/node:20-alpine AS frontend-builder
ARG NPM_CONFIG_REGISTRY=https://registry.npmjs.org/
WORKDIR /app
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npx vite build

# ===== Stage 2: Build backend =====
FROM ${DOCKERHUB_REGISTRY}/library/golang:1.25-alpine AS backend-builder
ARG APK_MIRROR=https://dl-cdn.alpinelinux.org/alpine
ARG GOPROXY=https://proxy.golang.org,direct
WORKDIR /app

RUN sed -i "s#https\?://dl-cdn.alpinelinux.org/alpine#${APK_MIRROR}#" /etc/apk/repositories && \
    apk add --no-cache curl

COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY skills/ ./skills/
COPY template/ /template/
COPY --from=frontend-builder /app/dist/ ./cmd/server/dist/
RUN CGO_ENABLED=0 go build -o /app/arcspace ./cmd/server && \
    CGO_ENABLED=0 go build -o /app/arcspace-diagrams ./cmd/diagrams

# ===== Stage 3: Runtime =====
FROM ${DOCKERHUB_REGISTRY}/library/alpine:3.20
ARG APK_MIRROR=https://dl-cdn.alpinelinux.org/alpine

RUN sed -i "s#https\?://dl-cdn.alpinelinux.org/alpine#${APK_MIRROR}#" /etc/apk/repositories && \
    apk add --no-cache ca-certificates tzdata openjdk17-jre graphviz curl && \
    curl -LsSf https://astral.sh/uv/install.sh | sh && \
    ln -s /root/.local/bin/uv /usr/local/bin/uv && \
    ln -s /root/.local/bin/uvx /usr/local/bin/uvx && \
    addgroup -g 1001 -S appgroup && \
    adduser -u 1001 -S appuser -G appgroup

COPY --from=backend-builder /app/arcspace /usr/local/bin/arcspace
COPY --from=backend-builder /app/arcspace-diagrams /usr/local/bin/arcspace-diagrams
COPY --from=backend-builder /app/skills /skills
COPY --from=backend-builder /template /template
COPY scripts/plantuml/plantuml-1.2026.6.jar /usr/local/lib/plantuml.jar

# Workspace — единая рабочая директория для AI-агента
COPY workspace/ /workspace/
RUN ln -s /skills /workspace/skills && \
    chown -R appuser:appgroup /workspace /skills /template

ENV PLANTUML_JAR=/usr/local/lib/plantuml.jar

USER appuser
WORKDIR /workspace
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=10s --start-period=40s --retries=3 \
  CMD curl -f http://localhost:8080/health || exit 1

CMD ["arcspace"]
