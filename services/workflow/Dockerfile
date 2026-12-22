# Build stage
# NOTE: Build context must be the repo root, not services/workflow/:
#   docker build -f services/workflow/Dockerfile .
FROM public.ecr.aws/docker/library/golang:1.26-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app

# Copy entire repo so replace directives (../../pkg/...) resolve correctly
COPY . .

# Set working directory to the workflow service so go.mod replace paths work
WORKDIR /app/services/workflow

RUN go mod download

ARG VERSION=dev
ARG COMMIT=
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X github.com/texauhq/texau-v3-workflows/services/workflow/buildinfo.Version=${VERSION} -X github.com/texauhq/texau-v3-workflows/services/workflow/buildinfo.Commit=${COMMIT}" \
    -o /app/main .

# Runtime stage
FROM public.ecr.aws/docker/library/alpine:3.20

RUN apk --no-cache add ca-certificates tzdata curl && \
    addgroup -g 1001 -S appgroup && \
    adduser -u 1001 -S appuser -G appgroup

WORKDIR /home/appuser

COPY --from=builder /app/main .

USER appuser

# Configuration comes from the environment (see .env.example at the repo root).
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --retries=3 \
  CMD curl -fsS http://localhost:8080/health || exit 1

CMD ["./main"]
