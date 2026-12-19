/**
 * Site configuration (`src/config/site.ts`) is read from `SITE_*` variables. Listing them under
 * `env` inlines them at build time into both the server and the browser bundles, so a client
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

/** @type {import('next').NextConfig} */
const nextConfig = {
  output: "standalone",
  reactStrictMode: true,
  poweredByHeader: false,
  env: Object.fromEntries(siteEnvironment.map((key) => [key, process.env[key] ?? ""])),
  async rewrites() {
    if (process.env.NODE_ENV !== "development") return [];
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
