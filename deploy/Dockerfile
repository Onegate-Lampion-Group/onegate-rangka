# Stage 1: Build Frontend SPA
FROM node:22-alpine AS web-builder
RUN corepack enable && corepack prepare pnpm@10.6.5 --activate
WORKDIR /app/apps/web
COPY apps/web/package.json apps/web/pnpm-lock.yaml apps/web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile --config.dangerously-allow-all-builds=true
COPY apps/web/ ./
RUN pnpm build

# Stage 2: Build Static Go Binary with embedded webdist
FROM golang:1.26-alpine AS api-builder
WORKDIR /app/apps/api
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/api/ ./
COPY --from=web-builder /app/apps/web/dist ./cmd/server/webdist
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /server ./cmd/server

# Stage 3: Distroless Nonroot Runtime (~2 MB base + binary)
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /
COPY --from=api-builder /server /server
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 CMD ["/server", "healthcheck"]
ENTRYPOINT ["/server"]
