# syntax=docker/dockerfile:1
# Multi-stage build: SvelteKit frontend, then a Go binary that embeds it.

FROM node:22-alpine AS frontend
WORKDIR /src
RUN corepack enable
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY frontend/package.json frontend/
RUN pnpm install --frozen-lockfile
COPY frontend frontend
RUN BUILD_PATH=/out pnpm --filter edb-frontend build

FROM golang:1.26-alpine AS backend
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend ./
COPY --from=frontend /out ./frontend/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/edb ./cmd/edb

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=backend /out/edb /edb
ENV EDB_LISTEN=:3000
EXPOSE 3000
USER nonroot:nonroot
ENTRYPOINT ["/edb"]
