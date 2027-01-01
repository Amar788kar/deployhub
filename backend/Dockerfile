# syntax=docker/dockerfile:1

# Build a static binary.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# No shell, no package manager, uid 65532.
FROM gcr.io/distroless/static-debian13:nonroot
LABEL org.opencontainers.image.source="https://github.com/Amar788kar/deployhub" \
      org.opencontainers.image.description="DeployHub API and deployment engine"
COPY --from=build /out/api /api
EXPOSE 8080
USER nonroot:nonroot
# "/api healthcheck" calls GET /healthz on the local listener (the image has no curl).
HEALTHCHECK --interval=15s --timeout=5s --start-period=20s --retries=3 CMD ["/api", "healthcheck"]
ENTRYPOINT ["/api"]
