import http from "node:http";
import type { AddressInfo } from "node:net";

/** A small site on which every rule of the crawl fails exactly once, beside pages that are in order. */
const PAGES: Record<string, string> = {
  "/": `<a href="/series">السلاسل</a> <a href="/gone">رابط قديم</a> <a href="mailto:a@b.c">بريد</a> <a href="#main">المحتوى</a>`,
  "/series": `<p>مسجد [اسم المسجد]</p> <a href="/series?page=2">التالي</a>`,
  "/series?page=2": `<section data-testid="coming-soon"></section>`,
  "/lectures": `<a href="https://facebook.example.com/sheikh">فيسبوك</a> <a href="https://www.youtube.com/x">يوتيوب</a>`,
  "/qa": `<p>لسه مفيش أسئلة منشورة.</p>`,
  "/exams": `<p>لسه مفيش اختبارات.</p>`,
  "/schedule": `<script type="application/ld+json">{"url":"http://minio:9000/a"}</script>`,
  "/about": `<img src="/cover.jpg"> <audio src="MEDIA/lesson.mp3"></audio> <script>const list = [1, 2];</script>`,
  "/search": `<link rel="canonical" href="https://alshimy.com/search"/>`,
};

export async function startBrokenSite(): Promise<{ site: string; media: string; asked: string[]; stop: () => Promise<void> }> {
  const asked: string[] = [];
  const server = http.createServer((request, response) => {
    asked.push(`${request.method} ${request.url}`);
    const site = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
    if (request.url === "/files/lesson.mp3") return void response.writeHead(206, { "Content-Type": "audio/mpeg" }).end("x");
    if (request.url === "/sitemap.xml") {
      return void response.writeHead(200, { "Content-Type": "application/xml" }).end("<urlset><url><loc>https://alshimy.com/about</loc></url></urlset>");
    }
    const page = PAGES[request.url ?? ""];
    response.writeHead(page === undefined ? 404 : 200, { "Content-Type": "text/html; charset=utf-8" });
    response.end(`<main>${(page ?? "").replace("MEDIA", `${site}/files`)}</main>`);
  });
  await new Promise<void>((ready) => server.listen(0, "127.0.0.1", ready));
  const site = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
  return { site, media: `${site}/files`, asked, stop: () => new Promise((done) => server.close(() => done())) };
}
