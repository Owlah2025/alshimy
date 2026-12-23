# The API's image with one more schema version, for the rehearsal's parts about
# database changes. The product's code is not touched: this copy is.
#   docker build -f deploy/test/next-schema.Dockerfile --build-arg API=IMAGE backend
ARG API
FROM golang:1.25.7-alpine3.22 AS build
ENV GOTOOLCHAIN=go1.26.5
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN sed -i -E 's/^([[:space:]]*MaxSchemaVersion[[:space:]]*=[[:space:]]*[A-Za-z]+)$/\1 + 1/' internal/db/schema.go \
    && grep -qE 'MaxSchemaVersion .*\+ 1$' internal/db/schema.go \
    && for program in api worker migrate; do CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "/out/alshimy-$program" "./cmd/$program" || exit 1; done

FROM ${API}
COPY --from=build /out/ /usr/local/bin/
