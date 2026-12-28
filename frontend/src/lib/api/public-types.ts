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
  exam: PublicExam | null;
};

/** What anybody may know about the exam of a series: numbers (spec 007). */
export type PublicExam = {
  series: { title: string; slug: string; image: string | null; award: SeriesCard["award_type"] };
  /** False while the series goes on. */
  open: boolean;
  questions: number;
  essays: number;
  points: number;
  duration_min: number;
  max_attempts: number;
  pass_pct: number;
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

/** A standalone item in a list. */
export type LectureRow = Omit<LessonRow, "number"> & { slug: string; type: Term; category: Term };

/** A علم with how much of it a visitor can open. */
export type CategoryCount = Term & { series_count: number; item_count: number };

/** One size of a film, with a list of its own. */
export type FilmLevel = { lines: number; url: string };

/** Our own film. `url` is the list of all levels; an iPhone needs the address of one (spec 005, research R12). */
export type OwnFilm = {
  source: "own";
  url: string;
  /** The larger first. A small film has one. */
  levels: FilmLevel[];
  /** The film's own length: a sound file by hand can have another one. */
  duration_sec: number;
  /** The sound has the same clock as the film. */
  sound_is_from_video: boolean;
};

/** What a lesson and a standalone item have in common. */
export type PublicItem = {
  id: string;
  title: string;
  description: string;
  recorded_at: string;
  duration_sec: number | null;
  video: { source: "youtube"; youtube_id: string } | OwnFilm | null;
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
  exam: PublicExam | null;
};

/** One standalone item. */
export type Lecture = PublicItem & { slug: string; type: Term; category: Term };

/** The series that opens the front page. */
export type HeroSeries = SeriesCard & { description: string; first_number: number | null };

/** A lesson or a standalone item in "latest". */
export type LatestRow =
  | (LessonRow & { kind: "lesson"; series: { title: string; slug: string } })
  | (LectureRow & { kind: "lecture"; series: null });

/** A series that a search found, with how many of its lessons match. */
export type SeriesResult = SeriesCard & { matching_lessons: number };

/** What a search found: the number of all results, and the first of them. */
export type Search = {
  query: string;
  series: { total: number; data: SeriesResult[] };
  lessons: { total: number; data: LatestRow[] };
  questions: { total: number; data: QuestionLine[] };
};

export type AnswerPart = "text" | "voice" | "lesson";

/** A published question as a line with a link to its page (`contracts/http-api.md` of spec 006). */
export type QuestionLine = { number: number; slug: string; title: string; category: Term | null; parts: AnswerPart[] };

/** A lesson or a lecture that an answer points to, from the second that was chosen. */
export type LinkedLesson = {
  title: string;
  series: { title: string; slug: string } | null;
  number: number | null;
  slug: string | null;
  at_sec: number | null;
};

/** A published question with its answer, which has at least one part. */
export type PublicQuestion = QuestionLine & {
  /** The longer text, when the title does not say all. */
  body: string;
  answered_at: string;
  answer: { text: string | null; voice: { url: string; duration_sec: number } | null; lesson: LinkedLesson | null };
};

export type QuestionPage = PublicQuestion & { related: QuestionLine[] };

/** One page of the published answers, and the علوم that have any. */
export type QuestionList = PublicList<PublicQuestion> & { categories: (Term & { count: number })[] };

/** What a search in the published answers found: the number of all, and the first of them. */
export type FoundQuestions = { total: number; data: PublicQuestion[] };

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

/** Where the lessons are given; a part that no admin has filled is null. */
export type Mosque = { name: string | null; address: string | null; map_url: string | null };

/** A page of the site map: its path, escaped, and the last change of what it shows. */
export type SitemapPage = { path: string; updated_at: string };

/** What an admin has filled of the about page; the rest is null. */
export type About = { about_text: string | null; sheikh_role_line: string | null; mosque: Mosque | null };

/** The week from Saturday to Friday, and the notices in force. Without any detail of the mosque, it is null. */
export type Schedule = { mosque: Mosque | null; notices: string[]; entries: WeekEntry[] };

/** The live stream that the site shows now, from YouTube or put there by an admin; it does not say which. */
export type LiveStream = {
  /** Another one for another stream; it stays while only the numbers change. */
  id: string;
  platform: "youtube" | "facebook" | "telegram" | "other";
  /** A card has a button to the platform instead of a player. */
  show_as: "player" | "card";
  youtube_id: string | null;
  /** Facebook's player. */
  embed_url: string | null;
  /** The stream at its platform. */
  url: string;
  title: string | null;
  started_at: string;
  viewers: number | null;
};

export type Home = {
  live: LiveStream | null;
  /** What opens the page without a live stream. */
  hero: ({ kind: "promo" } & PublicPromo) | { kind: "series"; series: HeroSeries } | { kind: "none" };
  ongoing_series: SeriesCard[];
  latest: LatestRow[];
  week: WeekEntry[];
  categories: CategoryCount[];
  questions: QuestionLine[];
};

/** The announcement of today. */
export type PublicPromo = {
  title: string;
  subtitle: string;
  image_url: string | null;
  /** A path of this site, or an https address. */
  link: string;
  /** Empty for «التفاصيل». */
  button_label: string;
};

export type PublicList<T> = { data: T[]; total: number; page: number; page_size: number };

/** One page of standalone items, with the types and the علوم that have any. */
export type LectureList = PublicList<LectureRow> & { types: Term[]; categories: Term[] };

/** One علم, with the first page of its series and of its standalone items. */
export type Category = CategoryCount & { series: SeriesCard[]; lectures: LectureRow[] };
