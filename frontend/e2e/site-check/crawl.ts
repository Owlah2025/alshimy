import { menuItems, openItems } from "../../src/components/layout/navigation";

/**
 * Reads a site like a visitor without JavaScript and says what is wrong with it (spec 009, FR-011). It
 * only reads: GET, no cookies, no form, and at most five requests a second, far below the site's limits.
 */
export type Problem = { rule: Rule; page: string; found: string };
export type Rule = "dead-link" | "placeholder" | "coming-soon" | "test-domain" | "development-address" | "file-elsewhere";

export type CrawlOptions = {
  /** The origin under test. The canonical addresses and the site map are read as addresses of it. */
  site: string;
  /** Where every file must come from: an origin, or an origin and a path. */
  media: string;
  /** Hosts that the data of a test run holds on purpose. Never given for the real site. */
  knownHosts?: readonly string[];
  /** The pause between two requests. */
  pauseMs?: number;
  /** More pages than this is a mistake of the crawl or of the site. */
  maxPages?: number;
};

const PLACEHOLDER = /\[\s*[؀-ۿ][^\]<]*\]/;
/** The old "coming soon" page: its mark and its two sentences. */
const COMING_SOON = /data-testid="coming-soon"|نجهّز هذه الصفحة الآن|قيد البناء، وسيُتاح/;
/** Names that RFC 2606 and RFC 6761 keep for tests. */
const TEST_HOST = /(^|\.)(test|example|invalid|example\.(com|net|org))$/;
/** This machine, a private network, or a service name of the Compose stack. */
const DEVELOPMENT_HOST = /^(localhost|.*\.localhost|.*\.local|0\.0\.0\.0|127\..*|10\..*|192\.168\..*|172\.(1[6-9]|2\d|3[01])\..*|\[::1?\]|[a-z0-9_-]+)$/;
const FILE = /\.(mp3|m4a|aac|ogg|wav|mp4|webm|m3u8|ts|m4s|pdf|jpe?g|png|webp|gif)$/i;

function decodeEntities(text: string): string {
  return text.replace(/&quot;/g, '"').replace(/&#x27;/g, "'").replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&");
}

/** The addresses in a page: its links and files, and the ones in its metadata and structured data. */
function addressesOf(html: string): { links: string[]; mentioned: string[] } {
  const markup = html.replace(/<script(?![^>]*application\/ld\+json)[^>]*>[\s\S]*?<\/script>/g, (script) => script.slice(0, script.indexOf(">") + 1));
  const links = [...markup.matchAll(/\s(?:href|src|poster)="([^"]*)"/g)].map((match) => decodeEntities(match[1]));
  const mentioned = [...html.matchAll(/https?:\/\/[^\s"'<>\\)]+/g)].map((match) => decodeEntities(match[0]));
  return { links, mentioned };
}

/** A filter of a filtered list leads to every combination of filters, so only its further pages are followed. */
function isCombination(from: URL, to: URL): boolean {
  return from.search !== "" && [...to.searchParams.keys()].some((name) => name !== "page" && !from.searchParams.has(name));
}

export async function crawl({ site, media, knownHosts = [], pauseMs = 200, maxPages = 5000 }: CrawlOptions): Promise<{ pages: number; problems: Problem[] }> {
  const origin = new URL(site).origin;
  const mediaRoot = media.replace(/\/$/, "");
  const known = new Set([new URL(origin).host, new URL(mediaRoot).host, ...knownHosts]);
  const problems = new Map<string, Problem>();
  const report = (rule: Rule, page: string, found: string) => problems.set(`${rule} ${found}`, problems.get(`${rule} ${found}`) ?? { rule, page, found });

  let last = 0;
  async function get(address: string, headers: Record<string, string> = {}): Promise<Response> {
    await new Promise((done) => setTimeout(done, Math.max(0, last + pauseMs - Date.now())));
    last = Date.now();
    return fetch(address, { headers, signal: AbortSignal.timeout(30_000) });
  }

  /** Each address to open, with the page that named it. */
  const queue = new Map<string, string>();
  const enqueue = (url: URL, from: string) => {
    url.hash = "";
    if (!queue.has(url.href)) queue.set(url.href, from);
  };
  enqueue(new URL("/", origin), "start");
  enqueue(new URL("/sitemap.xml", origin), "start");
  // The menu is drawn by a script, so its links are in no page's source.
  for (const { href } of openItems(menuItems)) enqueue(new URL(href, origin), "menu");

  /** Judges one address of a page, and queues it when it is one to open. */
  function judge(address: string, page: URL, follow: boolean) {
    let url: URL;
    try {
      url = new URL(address, page);
    } catch {
      return report("dead-link", page.href, address);
    }
    if (url.protocol !== "http:" && url.protocol !== "https:") return;
    if (!known.has(url.host)) {
      if (TEST_HOST.test(url.hostname)) report("test-domain", page.href, url.href);
      else if (DEVELOPMENT_HOST.test(url.hostname)) report("development-address", page.href, url.href);
    }
    const ours = url.origin === origin && !url.pathname.startsWith("/_next/");
    const inMedia = url.href.startsWith(`${mediaRoot}/`);
    if (follow && FILE.test(url.pathname) && !inMedia && !url.pathname.startsWith("/_next/")) report("file-elsewhere", page.href, url.href);
    else if (follow && (inMedia || (ours && !isCombination(page, url)))) enqueue(url, page.href);
  }

  let pages = 0;
  for (const [address, from] of queue) {
    if (++pages > maxPages) throw new Error(`The crawl passed ${maxPages} addresses; the last one was ${address}`);
    const file = !address.startsWith(`${origin}/`) || address.startsWith(`${mediaRoot}/`);
    let response: Response;
    try {
      // One byte says that a file is there.
      response = await get(address, file ? { Range: "bytes=0-0" } : {});
    } catch (error) {
      report("dead-link", from, `${address} (${error instanceof Error ? error.message : "no answer"})`);
      continue;
    }
    const type = response.headers.get("content-type") ?? "";
    if (response.status !== 200 && !(file && response.status === 206)) report("dead-link", from, `${address} (${response.status})`);
    if (file || !response.ok || !/html|xml/.test(type)) {
      await response.body?.cancel();
      continue;
    }
    const body = await response.text();
    const here = new URL(address);
    if (type.includes("xml") && !type.includes("html")) {
      for (const [, location] of body.matchAll(/<loc>([^<]*)<\/loc>/g)) {
        const { pathname, search } = new URL(decodeEntities(location));
        enqueue(new URL(pathname + search, origin), address);
        judge(decodeEntities(location), here, false);
      }
      continue;
    }
    const placeholder = body.match(PLACEHOLDER);
    if (placeholder) report("placeholder", address, placeholder[0]);
    const soon = body.match(COMING_SOON);
    if (soon) report("coming-soon", address, soon[0]);
    // A page names itself by its public address, which is another one than the site under test in a rehearsal.
    const canonical = decodeEntities(body.match(/<link rel="canonical" href="([^"]*)"/)?.[1] ?? "");
    if (canonical !== "") {
      const { pathname, search } = new URL(canonical, origin);
      enqueue(new URL(pathname + search, origin), address);
    }
    const { links, mentioned } = addressesOf(body.replace(/<link rel="canonical"[^>]*>/, ""));
    for (const link of links) judge(link, here, true);
    for (const mention of mentioned) judge(mention, here, false);
  }
  return { pages, problems: [...problems.values()] };
}
