# ===== Stage 1: Build frontend =====
FROM node:20-alpine AS frontend-builder
WORKDIR /app
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# ===== Stage 2: Build backend + d2 CLI =====
FROM golang:1.25-alpine AS backend-builder
WORKDIR /app

RUN apk add --no-cache curl

# Install d2 CLI for SVG rendering
COPY scripts/d2/d2-v0.7.1-linux-amd64.tar.gz /tmp/d2.tar.gz
RUN tar xzf /tmp/d2.tar.gz -C /usr/local/bin --strip-components=2 d2-v0.7.1/bin/d2 \
  && chmod +x /usr/local/bin/d2 \
  && rm /tmp/d2.tar.gz

COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend-builder /app/dist ./cmd/server/dist/
RUN CGO_ENABLED=0 go build -o /app/arcspace ./cmd/server

# ===== Stage 3: Runtime =====
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=backend-builder /app/arcspace /usr/local/bin/arcspace
COPY --from=backend-builder /usr/local/bin/d2 /usr/local/bin/d2
EXPOSE 8080
CMD ["arcspace"]
