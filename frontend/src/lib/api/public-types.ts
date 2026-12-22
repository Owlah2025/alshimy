/** The public content, as `contracts/http-api.md` of spec 003 names it. Only what is public is in it. */
export type PublicFile = { url: string; content_type: string; size_bytes: number };

/** A علم, or a type of standalone item. */
export type Term = { name: string; slug: string };

export type SeriesCard = {
  id: string;
  title: string;
  slug: string;
  category: Term;
  status: "ongoing" | "completed";
  award_type: "none" | "ijazah" | "certificate";
  lesson_count: number;
  /** Null while one of the public lessons has no duration (Q13). */
  total_duration_sec: number | null;
  last_lesson_on: string | null;
};

export type SeriesHeader = SeriesCard & {
  description: string;
  matn: PublicFile | null;
  share_image_url: string | null;
  first_number: number | null;
};

export type LessonRow = {
  id: string;
  number: number;
  title: string;
  recorded_at: string;
  duration_sec: number | null;
  has_video: boolean;
  has_audio: boolean;
};

export type LessonNumber = { id: string; number: number };

export type Attachment = PublicFile & { title: string };

/** A علم with how much of it a visitor can open. */
export type CategoryCount = Term & { series_count: number; item_count: number };

/** What a lesson and a standalone item have in common. */
export type PublicItem = {
  id: string;
  title: string;
  description: string;
  recorded_at: string;
  duration_sec: number | null;
  video: { source: "youtube"; youtube_id: string } | null;
  audio: PublicFile | null;
  attachments: Attachment[];
  share_image_url: string | null;
  updated_at: string;
};

export type Lesson = PublicItem & {
  number: number;
  series: SeriesCard;
  previous: LessonRow | null;
  next: LessonRow | null;
};

/** The series that opens the front page. */
export type HeroSeries = SeriesCard & { description: string; first_number: number | null };

type LatestFacts = Omit<LessonRow, "number">;

/** A lesson or a standalone item in "latest". */
export type LatestRow =
  | (LatestFacts & { kind: "lesson"; number: number; series: { title: string; slug: string } })
  | (LatestFacts & { kind: "lecture"; slug: string; type: Term; category: Term; series: null });

/** A lesson of the week; 1 is Saturday. */
export type WeekEntry = {
  weekday: number;
  time_text: string;
  title: string;
  note: string;
  series: { slug: string; category: Term } | null;
  notice: string | null;
  cancelled: boolean;
};

export type Home = {
  hero: { kind: "series"; series: HeroSeries } | { kind: "none" };
  ongoing_series: SeriesCard[];
  latest: LatestRow[];
  week: WeekEntry[];
  categories: CategoryCount[];
};

export type PublicList<T> = { data: T[]; total: number; page: number; page_size: number };
