/**
 * Site configuration (`src/config/site.ts`) is read from `SITE_*` variables. Listing them under
 * `env` inlines them at build time into both the server and the browser code, so a client
 * component renders the same name the server rendered. An unset variable stays empty and the
 * module's default applies.
 */
const siteEnvironment = [
  "SITE_URL",
  "SITE_NAME",
  "SITE_SHEIKH_NAME",
  "SITE_SHEIKH_SHORT_NAME",
  "SITE_MOSQUE_LINE",
  "SITE_YOUTUBE_URL",
  "SITE_FACEBOOK_URL",
  "SITE_TELEGRAM_URL",
  "SITE_TELEGRAM_BOT_URL",
];

/**
 * A private link opens the question of one person (spec 006, research R4): no other site learns it from a link on the page,
 * no search engine lists it, and nobody on the way keeps it. The edge says the same (`deploy/caddy/Caddyfile`).
 */
const privatePage = [
  { key: "Referrer-Policy", value: "no-referrer" },
  { key: "X-Robots-Tag", value: "noindex, nofollow" },
  { key: "Cache-Control", value: "private, no-store" },
];

/** The pages of a student's own account (spec 007, FR-009). Next says the same of a page that reads cookies; here it is on purpose. */
const accountPage = [
  { key: "X-Robots-Tag", value: "noindex, nofollow" },
  { key: "Cache-Control", value: "private, no-store" },
];

/** @type {import('next').NextConfig} */
const nextConfig = {
  output: "standalone",
  reactStrictMode: true,
  poweredByHeader: false,
  env: Object.fromEntries(siteEnvironment.map((key) => [key, process.env[key] ?? ""])),
  webpack(config) {
    // These files only hold words. Said here, a page downloads the areas that it shows, and not every word of the site.
    config.module.rules.push({ test: /[\\/]src[\\/]lib[\\/]strings(\.ts$|[\\/])/, sideEffects: false });
    return config;
  },
  async headers() {
    return [
      { source: "/ask/track/:path*", headers: privatePage },
      { source: "/me/:path*", headers: accountPage },
    ];
  },
  // In development, and in a build made for the local compose stack (ALSHIMY_PROXY_API=1), the
  // web server forwards /api to the Go API. A production build leaves /api to the edge in front of
  // both, so no rewrite is compiled in.
  async rewrites() {
    if (process.env.NODE_ENV !== "development" && process.env.ALSHIMY_PROXY_API !== "1") return [];
    const apiOrigin = (process.env.ALSHIMY_API_ORIGIN ?? "http://127.0.0.1:8080").replace(/\/$/, "");
    return [
      {
        source: "/api/:path*",
        destination: `${apiOrigin}/api/:path*`,
      },
    ];
  },
};

export default nextConfig;
