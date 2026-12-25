/** The block «يوتيوب» of the series editor (spec 004, D3). */
export const seriesYouTube = {
  title: "يوتيوب",
  playlist: "افتح القائمة على يوتيوب",
  syncHint: {
    ongoing: "كل 30 دقيقة: أي فيديو جديد في الـplaylist ينزل درس جديد",
    completed: "كل 6 ساعات عشان السلسلة مكتملة: أي فيديو جديد في الـplaylist ينزل درس جديد",
  },
  last: (since: string) => `آخر مزامنة: ${since}`,
  never: "لسه متزامنتش من ساعة الاستيراد.",
  now: "زامن دلوقتي",
  syncing: "بيتزامن…",
  added: (count: number, lessons: string) =>
    count === 0 ? "مفيش جديد." : `نزل ${count === 1 ? "درس جديد" : `${lessons} ${count <= 10 ? "جداد" : "جديد"}`}.`,
  hidden: (lessons: string) => `اتخفى ${lessons} عشان الفيديو مش موجود على يوتيوب.`,
  leftOut: (count: number) => `فيديوهات من غير دروس (${count})`,
  problems: {
    playlist_gone: "القائمة بقت خاصة أو اتمسحت من يوتيوب. الدروس زي ما هي، ومفيش جديد هينزل.",
    quota: "وصلنا للحد اليومي ليوتيوب. المزامنة هتكمل لوحدها بكرة.",
    unavailable: "يوتيوب مردش آخر مرة. هنجرّب تاني لوحدنا.",
    key_refused: "يوتيوب مش متوصل بالموقع، فالمزامنة واقفة.",
    too_long: "القائمة عدّت 1000 فيديو، فالمزامنة واقفة.",
  },
};
