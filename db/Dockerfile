# Migration image (texau-migrate): applies db/migrations and db/seeds, then exits.
# Build context must be the repo root:
#   docker build -f db/Dockerfile -t texau-migrate .
#
# pgvector/pgvector:pg17 is the same image the postgres service runs, so the psql
# client always matches the server's major version.
FROM pgvector/pgvector:pg17

ARG VERSION=dev
LABEL org.opencontainers.image.title="texau-migrate" \
      org.opencontainers.image.version=$VERSION

COPY db/migrations /db/migrations
COPY db/seeds /db/seeds
COPY scripts/db/migrate.sh /usr/local/bin/texau-migrate

ENV DB_DIR=/db
ENTRYPOINT ["sh", "/usr/local/bin/texau-migrate"]
