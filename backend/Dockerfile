# ===== Stage 1: Build frontend =====
FROM node:20-alpine AS frontend-builder
WORKDIR /app
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npx vite build

# ===== Stage 2: Build backend =====
FROM golang:1.25-alpine AS backend-builder
WORKDIR /app

RUN apk add --no-cache curl

COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY skills/ ./skills/
COPY --from=frontend-builder /app/dist/ ./cmd/server/dist/
RUN CGO_ENABLED=0 go build -o /app/arcspace ./cmd/server

# ===== Stage 3: Runtime =====
FROM alpine:3.20

# ===== Stage 2: Runtime =====
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata openjdk17-jre graphviz

COPY --from=backend-builder /app/arcspace /usr/local/bin/arcspace
COPY --from=backend-builder /app/skills /skills
COPY scripts/plantuml/plantuml-1.2026.6.jar /usr/local/lib/plantuml.jar

ENV PLANTUML_JAR=/usr/local/lib/plantuml.jar

EXPOSE 8080
CMD ["arcspace"]
