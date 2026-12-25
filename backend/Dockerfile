FROM golang:1.25.7-alpine3.22 AS build

ENV GOTOOLCHAIN=go1.26.5
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-api ./cmd/api \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-worker ./cmd/worker \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-migrate ./cmd/migrate \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-bootstrap-admin ./cmd/bootstrap-admin \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-email-preflight ./cmd/email-preflight

FROM build AS proof-build

RUN CGO_ENABLED=0 go test -c -trimpath -o /out/alshimy-e2e-seed ./cmd/e2e-seed \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-storage-fixture ./cmd/storage-fixture \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-youtube-fixture ./cmd/youtube-fixture \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alshimy-telegram-fixture ./cmd/telegram-fixture

# The tests of internal/media with the ffmpeg that is shipped (005, FR-039). They
# read their files and the migrations by the path they were built from, so this
# program keeps it: no -trimpath here.
FROM build AS media-test-build

RUN CGO_ENABLED=0 go test -c -tags=integration -o /out/media.test ./internal/media

# Its ffmpeg reads files that people upload, so this has to be a version of
# Alpine whose community part still gets repairs (005, research R15).
FROM alpine:3.24.4 AS runtime-base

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
COPY --from=proof-build /out/alshimy-telegram-fixture /usr/local/bin/alshimy-telegram-fixture
COPY --from=build /out/alshimy-bootstrap-admin /usr/local/bin/alshimy-bootstrap-admin
COPY --from=build /src/internal/db/migrations ./internal/db/migrations

ENTRYPOINT ["alshimy-e2e-seed"]

# Never shipped: scripts/media-test.sh builds and runs it, against a database and
# a Redis of its caller.
FROM runtime-base AS media-test

COPY --from=media-test-build /out/media.test /usr/local/bin/media.test
COPY --from=media-test-build /src/internal/media/testdata /src/internal/media/testdata
COPY --from=media-test-build /src/internal/db/migrations /src/internal/db/migrations

WORKDIR /src/internal/media

ENTRYPOINT ["media.test"]

FROM runtime-base AS runtime

ARG ALSHIMY_REVISION=unknown
LABEL org.opencontainers.image.revision=$ALSHIMY_REVISION

COPY --from=build /out/alshimy-api /usr/local/bin/alshimy-api
# Nobody but root may read this one. Linux then also hides what a process of it
# was started with from other processes of the same user, and those are the keys:
# a film that breaks out of ffmpeg must not find them (005, research R15).
COPY --from=build --chmod=0711 /out/alshimy-worker /usr/local/bin/alshimy-worker
COPY --from=build /out/alshimy-migrate /usr/local/bin/alshimy-migrate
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
