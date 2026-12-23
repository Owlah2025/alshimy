FROM golang:1.25.7-alpine3.22 AS build

ENV GOTOOLCHAIN=go1.26.5
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-api ./cmd/api \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-worker ./cmd/worker \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-migrate ./cmd/migrate \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-enhancement-drain ./cmd/enhancement-drain

FROM build AS proof-build

RUN CGO_ENABLED=0 go test -c -trimpath -o /out/alshimy-e2e-seed ./cmd/e2e-seed \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-storage-fixture ./cmd/storage-fixture \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-youtube-fixture ./cmd/youtube-fixture \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-bootstrap-admin ./cmd/bootstrap-admin

FROM alpine:3.22.5 AS runtime-base

ARG ALSHIMY_REVISION=unknown
LABEL org.opencontainers.image.revision=$ALSHIMY_REVISION

RUN apk add --no-cache ca-certificates ffmpeg tzdata \
    && addgroup -S alshimy \
    && adduser -S -G alshimy alshimy

WORKDIR /app

USER alshimy

FROM runtime-base AS proof

ARG ALSHIMY_REVISION=unknown
LABEL org.opencontainers.image.revision=$ALSHIMY_REVISION

COPY --from=proof-build /out/alshimy-e2e-seed /usr/local/bin/alshimy-e2e-seed
COPY --from=proof-build /out/alshimy-storage-fixture /usr/local/bin/alshimy-storage-fixture
COPY --from=proof-build /out/alshimy-youtube-fixture /usr/local/bin/alshimy-youtube-fixture
# The Administrator bootstrap lives only in this explicitly selected proof
# target, never in the default runtime image. The disposable stack keeps
# PostgreSQL off the host, so the command has to run inside the Compose network. It reads its
# passphrase from BOOTSTRAP_ADMIN_PASSWORD, refuses a second Administrator, and
# has no password flag.
COPY --from=proof-build /out/alshimy-bootstrap-admin /usr/local/bin/alshimy-bootstrap-admin
COPY --from=build /src/internal/db/migrations ./internal/db/migrations

ENTRYPOINT ["alshimy-e2e-seed"]

FROM runtime-base AS runtime

ARG ALSHIMY_REVISION=unknown
LABEL org.opencontainers.image.revision=$ALSHIMY_REVISION

COPY --from=build /out/alshimy-api /usr/local/bin/alshimy-api
COPY --from=build /out/alshimy-worker /usr/local/bin/alshimy-worker
COPY --from=build /out/alshimy-migrate /usr/local/bin/alshimy-migrate
# The read-only enhancement drain check: it reports whether any media
# enhancement work is still queued. It writes nothing.
COPY --from=build /out/alshimy-enhancement-drain /usr/local/bin/alshimy-enhancement-drain
COPY --from=build /src/internal/db/migrations ./internal/db/migrations

EXPOSE 8080

CMD ["alshimy-api"]
