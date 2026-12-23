FROM golang:1.25.7-alpine3.22 AS build

ENV GOTOOLCHAIN=go1.26.5
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-api ./cmd/api \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-worker ./cmd/worker \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-migrate ./cmd/migrate \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-enhancement-drain ./cmd/enhancement-drain \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-bootstrap-admin ./cmd/bootstrap-admin \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-email-preflight ./cmd/email-preflight

FROM build AS proof-build

RUN CGO_ENABLED=0 go test -c -trimpath -o /out/alshimy-e2e-seed ./cmd/e2e-seed \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-storage-fixture ./cmd/storage-fixture \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-youtube-fixture ./cmd/youtube-fixture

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
COPY --from=build /out/alshimy-bootstrap-admin /usr/local/bin/alshimy-bootstrap-admin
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
# The first Administrator and the check of the email account are made on the
# server itself, where PostgreSQL has no address outside the Compose network and
# no Go is installed, so the two commands have to be in this image (009, A4).
# Neither is a way in: the bootstrap reads its password only from
# BOOTSTRAP_ADMIN_PASSWORD, refuses a second Administrator and has no password
# flag, and no program of this image starts it.
COPY --from=build /out/alshimy-bootstrap-admin /usr/local/bin/alshimy-bootstrap-admin
COPY --from=build /out/alshimy-email-preflight /usr/local/bin/alshimy-email-preflight
COPY --from=build /src/internal/db/migrations ./internal/db/migrations

EXPOSE 8080

CMD ["alshimy-api"]
