import type { Metadata } from "next";
import { notFound } from "next/navigation";
import {
  Award,
  BookOpen,
  CalendarDays,
  ClipboardCheck,
  Download,
  FileText,
  Headphones,
  House,
  MessageCircleQuestion,
  Mic,
  Moon,
  Pause,
  Play,
  Radio,
  Search,
  Send,
  Share2,
  type LucideIcon,
} from "lucide-react";
import { styleguideEnabled } from "@/lib/styleguide";
import { siteConfig } from "@/config/site";
import { cn } from "@/lib/utils";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "الديزاين سيستم",
  robots: { index: false, follow: false },
};

/*
 * `/styleguide` reproduces the Tokens artboard (`design/prototype/Tokens.dc.html`), section by
 * section, from the site's own tokens: every swatch is painted with its Tailwind token, never with a
 * copied colour, so the page shows what the components actually use. The hex beside each swatch is
 * its label from DESIGN_SYSTEM.md §2. Development only (`src/lib/styleguide.ts`).
 */

type Swatch = { name: string; token: string; hex: string; className: string };

const lightSwatches: Swatch[] = [
  { name: "كحلي غامق", token: "navy-900", hex: "#13263D", className: "bg-sh-navy-900" },
  { name: "كحلي · أساسي", token: "--primary", hex: "#1F3B5C", className: "bg-sh-navy-700" },
  { name: "كحلي فاتح", token: "navy-50", hex: "#EEF2F7", className: "bg-sh-navy-50" },
  { name: "ذهبي", token: "--accent", hex: "#B8935A", className: "bg-sh-gold-500" },
  { name: "ذهبي فاتح", token: "gold-300", hex: "#D9C29A", className: "bg-sh-gold-300" },
  { name: "ذهبي خلفية", token: "gold-50", hex: "#F7F0E4", className: "bg-sh-gold-50" },
  { name: "ذهبي نص", token: "gold-700", hex: "#7A5E33", className: "bg-sh-gold-700" },
  { name: "الصفحة", token: "--background", hex: "#F6F4EF", className: "bg-sh-ivory" },
  { name: "الكارت", token: "--card", hex: "#FFFFFF", className: "bg-white" },
  { name: "الحدود", token: "--border", hex: "#E6E0D4", className: "bg-sh-sand-200" },
  { name: "النص", token: "--foreground", hex: "#1A2230", className: "bg-sh-ink-900" },
  { name: "نص ثانوي", token: "ink-600", hex: "#4E5868", className: "bg-sh-ink-600" },
  { name: "نص خافت", token: "--muted-foreground", hex: "#5F6876", className: "bg-sh-ink-500" },
  { name: "نجاح", token: "success", hex: "#17603B", className: "bg-sh-success" },
  { name: "مباشر وخطأ", token: "--destructive", hex: "#B42318", className: "bg-sh-live" },
];

/* Painted inside a `.dark` box, so the semantic tokens take their dark values. */
const darkSwatches: Swatch[] = [
  { name: "الصفحة", token: "", hex: "#0E1726", className: "bg-background" },
  { name: "الكارت", token: "", hex: "#16233A", className: "bg-card" },
  { name: "الحدود", token: "", hex: "#27364F", className: "bg-border" },
  { name: "النص", token: "", hex: "#EEF1F5", className: "bg-foreground" },
  { name: "نص ثانوي", token: "", hex: "#AEB8C7", className: "bg-muted-foreground" },
  { name: "أساسي ذهبي", token: "", hex: "#C9A66B", className: "bg-primary" },
];

const mapping: { token: string; before: string; after: string }[] = [
  { token: "--primary", before: "blue-600 #1E4ED8", after: "navy-700 #1F3B5C" },
  { token: "accent (brand)", before: "orange #FF7E4D", after: "gold #B8935A" },
  { token: "--background", before: "slate #F8FAFC", after: "ivory #F6F4EF" },
  { token: "--foreground", before: "navy #0D1B2A", after: "ink #1A2230" },
  { token: "--border", before: "ink-200 #E2E8F0", after: "warm #E6E0D4" },
  { token: "font-display", before: "Alexandria", after: "Amiri" },
  { token: "font-body", before: "IBM Plex Sans Arabic", after: "IBM Plex Sans Arabic (نفسه)" },
  { token: "radius", before: "6 / 10 / 16 / 24 / pill", after: "6 / 8 / 12 / 20 / pill" },
  { token: "Button shape", before: "pill", after: "8px" },
  { token: "Icons · player · themes", before: "Lucide · hls.js · next-themes", after: "نفس الشيء" },
];

const radii = [
  { label: "6", className: "rounded-sm" },
  { label: "8", className: "rounded-md" },
  { label: "12", className: "rounded-lg" },
  { label: "20", className: "rounded-xl" },
  { label: "pill", className: "rounded-pill" },
];

const spaces = [
  { label: "4", className: "size-1" },
  { label: "8", className: "size-2" },
  { label: "12", className: "size-3" },
  { label: "16", className: "size-4" },
  { label: "24", className: "size-6" },
  { label: "32", className: "size-8" },
  { label: "48", className: "size-12" },
];

/** The prototype's small mosque: lucide-react 0.417 has none (DESIGN_SYSTEM.md §6). */
function MosqueIcon({ className }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.75}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className={className}
    >
      <path d="M2 21h20M4 21V9M3 9h2M4 9V6M8 21v-6a4 4 0 0 1 8 0v6M12 11V8M20 21V9M19 9h2M20 9V6" />
    </svg>
  );
}

const icons: { name: string; Icon: LucideIcon | typeof MosqueIcon }[] = [
  { name: "house", Icon: House },
  { name: "book-open", Icon: BookOpen },
  { name: "message-circle-question", Icon: MessageCircleQuestion },
  { name: "search", Icon: Search },
  { name: "headphones", Icon: Headphones },
  { name: "radio", Icon: Radio },
  { name: "download", Icon: Download },
  { name: "share-2", Icon: Share2 },
  { name: "mic", Icon: Mic },
  { name: "send", Icon: Send },
  { name: "award", Icon: Award },
  { name: "clipboard-check", Icon: ClipboardCheck },
  { name: "calendar", Icon: CalendarDays },
  { name: "mosque", Icon: MosqueIcon },
  { name: "file-text", Icon: FileText },
  { name: "moon", Icon: Moon },
];

const card = "rounded-lg border border-sh-sand-200 bg-white";
const sectionTitle = "mb-4 font-display text-h1 font-bold text-sh-navy-900";
const badge = "rounded-sm px-2.5 py-[3px] text-caption font-semibold";
const button = "inline-flex h-[46px] items-center rounded-md px-5";

export default function StyleguidePage() {
  if (!styleguideEnabled({ APP_ENV: process.env.APP_ENV, NODE_ENV: process.env.NODE_ENV })) notFound();

  // The artboard is a light page; the dark preview carries its own `.dark` box.
  return (
    <main
      id="main"
      className="min-h-dvh bg-sh-ivory font-body text-sh-ink-900"
      style={{ colorScheme: "light" }}
      data-testid="styleguide"
    >
      <div className="mx-auto flex max-w-[1280px] flex-col gap-12 px-6 pb-[72px] pt-14 lg:px-16">
        <header className="bg-pattern rounded-xl px-6 py-10 text-sh-ivory lg:px-12">
          <p className="text-[15px] text-sh-gold-300">الديزاين سيستم · نسخة 0.1</p>
          <h1 className="mt-2 font-display text-[40px] font-bold leading-[1.3] text-white lg:text-[52px]">
            {siteConfig.name}
          </h1>
          <p className="mt-2 max-w-[820px] text-lg leading-[1.7] text-on-navy-muted">
            هيكل جريدكس كما هو: tokens بأسلوب shadcn بقيم HSL للفاتح والداكن، شبكة مسافات 4px، أيكونات Lucide، مشغّل
            hls.js، و components الـui. المتغيّر: الألوان (كحلي وذهبي)، خط العناوين (Amiri)، والزوايا.
          </p>
        </header>

        <section aria-labelledby="sg-light">
          <h2 id="sg-light" className={sectionTitle}>
            الألوان · الوضع الفاتح
          </h2>
          <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-5">
            {lightSwatches.map((swatch) => (
              <div key={swatch.name} className={cn(card, "overflow-hidden")}>
                <div className={cn("h-[84px] border-b border-sh-sand-200", swatch.className)} />
                <div className="px-3 py-2.5">
                  <div className="text-[15px] font-semibold">{swatch.name}</div>
                  <div dir="ltr" className="text-end text-caption text-sh-ink-500">
                    {swatch.token} · {swatch.hex}
                  </div>
                </div>
              </div>
            ))}
          </div>
        </section>

        <section className="grid gap-8 lg:grid-cols-2" aria-labelledby="sg-dark">
          <div>
            <h2 id="sg-dark" className={sectionTitle}>
              الوضع الداكن
            </h2>
            <div className="dark grid grid-cols-3 gap-3">
              {darkSwatches.map((swatch) => (
                <div key={swatch.name} className="overflow-hidden rounded-lg border border-sh-sand-200 bg-white">
                  <div className={cn("h-16", swatch.className)} />
                  <div className="px-2.5 py-2">
                    <div className="text-small font-semibold text-sh-ink-900">{swatch.name}</div>
                    <div dir="ltr" className="text-end text-xs text-sh-ink-500">
                      {swatch.hex}
                    </div>
                  </div>
                </div>
              ))}
            </div>
            <p className="mt-3 text-small text-sh-ink-600">
              في الداكن الكحلي بيبقى الخلفية، والزرار الأساسي بيبقى ذهبي بنص كحلي عشان التباين.
            </p>
          </div>
          <div className="dark flex flex-col gap-3.5 rounded-xl bg-background p-7 text-foreground">
            <span className="text-caption text-muted-foreground">معاينة: صفحة الدرس في الوضع الداكن</span>
            <div className="rounded-lg border border-border bg-card p-[18px]">
              <div className="font-display text-[26px] font-bold text-foreground">الحديث الثالث: بني الإسلام على خمس</div>
              <div className="mt-1 text-small text-muted-foreground">شرح الأربعين النووية · 42 دقيقة</div>
              <div className="relative mt-4 h-2 rounded-pill bg-border">
                <div className="absolute inset-y-0 start-0 w-[30%] rounded-pill bg-primary" />
              </div>
              <div className="mt-4 flex gap-2.5">
                <span className="inline-flex h-11 items-center rounded-md bg-primary px-5 font-semibold text-primary-foreground">
                  تشغيل
                </span>
                <span className="inline-flex h-11 items-center rounded-md border border-button-outline px-[18px] font-medium text-button-outline-foreground">
                  تحميل MP3
                </span>
              </div>
            </div>
            <div className="flex gap-2">
              <span className={cn(badge, "bg-badge-ongoing text-badge-ongoing-foreground")}>متجدد</span>
              <span className={cn(badge, "bg-badge-completed text-badge-completed-foreground")}>مكتملة</span>
              <span className="text-small text-primary underline">رابط</span>
            </div>
          </div>
        </section>

        <section aria-labelledby="sg-map">
          <h2 id="sg-map" className={sectionTitle}>
            من جريدكس لموقع الشيخ
          </h2>
          <div className={cn(card, "overflow-x-auto")}>
            <table className="w-full min-w-[640px] border-collapse text-small">
              <thead>
                <tr className="bg-sh-navy-900 text-start font-semibold text-white">
                  <th scope="col" className="w-[220px] px-4 py-3 text-start">
                    الـtoken
                  </th>
                  <th scope="col" className="px-4 py-3 text-start">
                    جريدكس
                  </th>
                  <th scope="col" className="px-4 py-3 text-start">
                    موقع الشيخ
                  </th>
                </tr>
              </thead>
              <tbody>
                {mapping.map((row) => (
                  <tr key={row.token} className="border-t border-sh-sand-200">
                    <th scope="row" dir="ltr" className="px-4 py-2.5 text-end font-semibold">
                      {row.token}
                    </th>
                    <td className="px-4 py-2.5 text-sh-ink-500">{row.before}</td>
                    <td className="px-4 py-2.5">{row.after}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        <section className="grid gap-8 lg:grid-cols-2">
          <div>
            <h2 className={sectionTitle}>الخطوط</h2>
            <div className={cn(card, "flex flex-col gap-3.5 px-6 py-5")}>
              <div>
                <div className="mb-1.5 text-xs text-sh-ink-500">Display · Amiri 700 · 40/1.45</div>
                <div className="font-display text-display font-bold text-sh-navy-900">شرح الأربعين النووية</div>
              </div>
              <div>
                <div className="mb-1 text-xs text-sh-ink-500">H1 · Amiri 700 · 32/1.35</div>
                <div className="font-display text-h1 font-bold text-sh-navy-900">السلاسل الجارية</div>
              </div>
              <div>
                <div className="text-xs text-sh-ink-500">H2 · Amiri 700 · 22/1.4</div>
                <div className="font-display text-h2 font-bold text-sh-navy-900">آخر الدروس</div>
              </div>
              <div>
                <div className="text-xs text-sh-ink-500">Title · IBM Plex Sans Arabic 600 · 16</div>
                <div className="text-title font-semibold">الحديث الثالث: بني الإسلام على خمس</div>
              </div>
              <div>
                <div className="text-xs text-sh-ink-500">Body · IBM Plex Sans Arabic 400 · 16/1.8</div>
                <div className="text-body text-sh-ink-600">شرح حديث ابن عمر رضي الله عنهما في أركان الإسلام الخمسة.</div>
              </div>
              <div>
                <div className="text-xs text-sh-ink-500">Caption · 13 · ‎#5F6876</div>
                <div className="text-caption text-sh-ink-500">12 مارس 2026 · 42 دقيقة</div>
              </div>
            </div>
            <p className="mt-2.5 text-small text-sh-ink-600">أرقام لاتينية 0–9 في كل الواجهة، زي قاعدة جريدكس.</p>
          </div>
          <div>
            <h2 className={sectionTitle}>الزوايا والمسافات</h2>
            <div className={cn(card, "px-6 py-5")}>
              <div className="flex items-end gap-4">
                {radii.map((radius) => (
                  <div key={radius.label} className="flex flex-col items-center gap-1.5">
                    <span className={cn("size-[72px] border-[1.5px] border-sh-navy-700 bg-sh-navy-50", radius.className)} />
                    <span className="text-xs text-sh-ink-500">{radius.label}</span>
                  </div>
                ))}
              </div>
              <div className="mt-6 flex items-end gap-3">
                {spaces.map((space) => (
                  <div key={space.label} className="flex flex-col items-center gap-1.5">
                    <span className={cn("rounded-[2px] bg-sh-gold-500", space.className)} />
                    <span className="text-xs text-sh-ink-500">{space.label}</span>
                  </div>
                ))}
              </div>
              <p className="mt-4 text-small text-sh-ink-600">
                أزرار وحقول 8 · كروت 12 · الـHero والشيتس 20 · الشارات pill. ظلال كحلية خفيفة زي جريدكس، والحركة
                120/200/320ms.
              </p>
            </div>
          </div>
        </section>

        <section aria-labelledby="sg-icons">
          <h2 id="sg-icons" className={sectionTitle}>
            الأيكونات · Lucide outline · سُمك 1.75
          </h2>
          <div className="grid grid-cols-4 gap-3 sm:grid-cols-8">
            {icons.map(({ name, Icon }) => (
              <div key={name} className={cn(card, "flex flex-col items-center gap-2 px-2 py-4 text-sh-navy-700")}>
                <Icon className="size-[26px]" strokeWidth={1.75} aria-hidden />
                <span dir="ltr" className="text-xs text-sh-ink-500">
                  {name}
                </span>
              </div>
            ))}
          </div>
        </section>

        <section aria-labelledby="sg-components">
          <h2 id="sg-components" className={sectionTitle}>
            المكوّنات
          </h2>
          <div className="grid gap-6 lg:grid-cols-2">
            <div className={cn(card, "px-6 py-5")}>
              <p className="mb-3 text-small font-semibold text-sh-ink-500">الأزرار</p>
              <div className="flex flex-wrap gap-2.5">
                <span className={cn(button, "bg-sh-navy-700 font-semibold text-white")}>أساسي</span>
                <span className={cn(button, "bg-sh-gold-500 font-semibold text-sh-navy-900")}>ذهبي (واحد في الصفحة)</span>
                <span className={cn(button, "border border-sh-navy-700 font-semibold text-sh-navy-700")}>ثانوي</span>
                <span className={cn(button, "font-medium text-sh-navy-700")}>شفاف</span>
                <span className={cn(button, "border border-sh-sand-300 font-semibold text-sh-live")}>رفض</span>
              </div>
              <p className="mb-3 mt-5 text-small font-semibold text-sh-ink-500">الشارات</p>
              <div className="flex flex-wrap gap-2">
                <span className={cn(badge, "bg-badge-ongoing text-badge-ongoing-foreground")}>متجدد</span>
                <span className={cn(badge, "bg-badge-completed text-badge-completed-foreground")}>مكتملة</span>
                <span className={cn(badge, "rounded-pill bg-sh-live text-white")}>مباشر الآن</span>
                <span className={cn(badge, "border border-badge-award text-badge-award-foreground")}>عليها إجازة</span>
                <span className={cn(badge, "bg-badge-category text-badge-category-foreground")}>فقه</span>
              </div>
              <p className="mb-2 mt-5 text-small font-semibold text-sh-ink-500">حقل</p>
              <div className="flex h-12 items-center rounded-md border border-sh-sand-300 px-3.5 text-sh-ink-500">
                اكتب سؤالك هنا
              </div>
            </div>
            <div className="flex flex-col gap-4">
              <div className={cn(card, "flex items-center gap-3 p-3.5")}>
                <span className="flex size-10 items-center justify-center rounded-full bg-sh-navy-50 text-sh-navy-700">
                  <Play className="size-4 fill-current" strokeWidth={0} aria-hidden />
                </span>
                <span className="flex flex-1 flex-col">
                  <span className="font-semibold">صف درس</span>
                  <span className="text-caption text-sh-ink-500">السلسلة · المدة · فيديو وصوت</span>
                </span>
                <span className="text-caption text-sh-ink-500">42 د</span>
              </div>
              <div className="bg-pattern rounded-lg p-5 text-sh-ivory">
                <span className="text-caption text-sh-gold-300">الزخرفة: في الـHero والفوتر وغلاف السلسلة بس</span>
                <div className="mt-1.5 font-display text-[28px] font-bold text-white">نجمة ثمانية · ذهبي 14% على كحلي</div>
              </div>
              <div className="flex h-16 items-center gap-2.5 rounded-lg bg-sh-navy-900 px-3.5 text-sh-ivory">
                <span className="flex size-10 items-center justify-center rounded-full bg-sh-gold-500 text-sh-navy-900">
                  <Pause className="size-4 fill-current" strokeWidth={0} aria-hidden />
                </span>
                <span className="font-semibold">المشغّل المصغّر · ثابت فوق الشريط السفلي</span>
              </div>
            </div>
          </div>
        </section>

        <section className={cn(card, "px-6 py-5")} aria-labelledby="sg-rules">
          <h2 id="sg-rules" className="mb-2.5 font-display text-[26px] font-bold text-sh-navy-900">
            قواعد
          </h2>
          <ul className="list-disc ps-5 text-[15px] leading-loose text-sh-ink-600">
            <li>زرار ذهبي واحد بس في الشاشة، والباقي كحلي أو ثانوي (زي قاعدة البرتقالي الواحد في جريدكس).</li>
            <li>كل النصوص AA على الأقل: الذهبي كنص على فاتح بيبقى #7A5E33، و#B8935A للخلفيات والحدود بس.</li>
            <li>عربي بس، RTL: الأسهم ومؤشر التقدم بيمشوا من اليمين للشمال.</li>
            <li>أهداف اللمس 44px على الأقل، والشريط السفلي 4 أقسام: الرئيسية · السلاسل · اسأل الشيخ · بحث.</li>
          </ul>
        </section>
      </div>
    </main>
  );
}
