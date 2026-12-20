FROM node:22.22.3-alpine3.22 AS dependencies

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci

FROM node:22.22.3-alpine3.22 AS build

WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
ENV NODE_OPTIONS=--no-network-family-autoselection

# Site configuration (`src/config/site.ts`) is inlined at build time; an unset value keeps the
# default from specs/001-foundation-shell/data-model.md.
ARG SITE_URL SITE_NAME SITE_SHEIKH_NAME SITE_SHEIKH_SHORT_NAME SITE_MOSQUE_LINE \
    SITE_YOUTUBE_URL SITE_FACEBOOK_URL SITE_TELEGRAM_URL SITE_TELEGRAM_BOT_URL
# Only the local compose stack sets these: the web server then forwards /api to the API service.
ARG ALSHIMY_PROXY_API ALSHIMY_API_ORIGIN

COPY --from=dependencies /app/node_modules ./node_modules
COPY . .
RUN npm run build

FROM node:22.22.3-alpine3.22

ARG ALSHIMY_REVISION=unknown
LABEL org.opencontainers.image.revision=$ALSHIMY_REVISION

WORKDIR /app
ENV NODE_ENV=production
ENV NEXT_TELEMETRY_DISABLED=1
ENV HOSTNAME=0.0.0.0
ENV PORT=3000

COPY --from=build --chown=node:node /app/.next/standalone ./
COPY --from=build --chown=node:node /app/.next/static ./.next/static
# `next build` copies neither `public/` nor `.next/static` into the standalone
# output, so both have to be placed beside `server.js` here. Without this the
# files in `public/` (the pattern tile) are 404s in the built image while
# working in `next dev`, which serves `public/` from the source tree.
COPY --from=build --chown=node:node /app/public ./public

USER node
EXPOSE 3000

CMD ["sh", "-ec", ": \"${ALSHIMY_API_ORIGIN:?ALSHIMY_API_ORIGIN is required}\"; exec node server.js"]
