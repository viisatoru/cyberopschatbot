# CyberOps AI Chatbot (Docker Model Runner) - Ready-to-run project

This repository contains a ready-to-copy project tree that demonstrates a Docker Model Runner powered CyberOps AI Chatbot with:
- React frontend (streaming chat UI)
- Go backend that integrates with Docker Model Runner (via CLI)
- Observability: Prometheus, Grafana, Jaeger
- Docker Compose orchestration

WARNING: For development convenience this project mounts `/var/run/docker.sock` into the backend container so it can run `docker model ...`.
**Do not** use this pattern in multi-tenant or untrusted environments. See SECURITY notes below.

## Quick start (development)
1. Ensure Docker Desktop (or Docker Engine) is installed and Docker Model Runner feature is enabled.
2. Pull a model you want to use (example):
   ```bash
   docker model pull ai/llama3.2:1B-Q8_0
   ```
3. From this project root run:
   ```bash
   docker compose up -d --build
   ```
4. Open:
   - Frontend: http://localhost:3000
   - Grafana: http://localhost:3001 (admin/admin)
   - Prometheus UI: http://localhost:9090
   - Jaeger: http://localhost:16686

## Project layout
- `backend/` - Go backend (API, SSE streaming, Model Runner CLI integration)
- `frontend/` - React frontend (TypeScript + Vite-like layout)
- `prometheus/` - Prometheus configuration
- `grafana/` - Grafana provisioning (datasource)
- `docker-compose.yml` - Orchestration

## Security & Production notes
- Avoid mounting the Docker socket in production. Instead run Model Runner on a dedicated host and call its HTTP API.
- Add authentication (API keys / OIDC), rate limits, prompt sanitization and RBAC.
- Add proper TLS, secrets management, and do not expose Grafana with default credentials.

## Next steps
- Swap CLI usage for direct OpenAI-compatible HTTP calls to Model Runner.
- Add worker pool, request queuing, and model instance pooling.
- Add dashboard exports and alerting rules for Grafana.

