# Build stage
# NOTE: Build context must be the repo root, not services/backend/:
#   docker build -f services/backend/Dockerfile .
FROM public.ecr.aws/docker/library/golang:1.26-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

# Copy entire repo so replace directives (../../pkg/...) resolve correctly
COPY . .

# Set working directory to the backend service so go.mod replace paths work
WORKDIR /app/services/backend

RUN go mod download

ARG VERSION=dev
ARG COMMIT=
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X github.com/texauhq/texau-v3-workflows/services/backend/buildinfo.Version=${VERSION} -X github.com/texauhq/texau-v3-workflows/services/backend/buildinfo.Commit=${COMMIT}" \
    -o /app/backend . && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/texau-admin ./cmd/texau-admin

# Runtime stage
FROM public.ecr.aws/docker/library/alpine:3.20

RUN apk --no-cache add ca-certificates tzdata curl && \
    addgroup -g 1001 -S appgroup && \
    adduser -u 1001 -S appuser -G appgroup

WORKDIR /home/appuser

COPY --from=builder /app/backend .
COPY --from=builder /app/texau-admin /app/texau-admin

USER appuser

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD curl -fsS http://localhost:8080/api/v1 || exit 1

CMD ["./backend"]
