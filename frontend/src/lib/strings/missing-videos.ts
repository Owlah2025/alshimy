/** The question over the lessons of a series (spec 004, FR-016). */
export const missingVideos = {
  title: "فيديوهات مش موجودة",
  question: "أكتر من نص دروس السلسلة فيديوهاتها مش موجودة. ماخفيناش حاجة. بص عليها على يوتيوب الأول.",
  siteQuestion: (limit: string) =>
    `الموقع بيخفي لوحده ${limit} في اليوم بالكتير، والفيديوهات اللي مش موجودة على يوتيوب أكتر من كده. الدروس دي ماخفيناهاش. بص عليها على يوتيوب الأول.`,
  lecture: "مادة مفردة",
  list: (lessons: string) => `اعرض الدروس (${lessons})`,
  hide: (lessons: string) => `أيوه، اخفي ${lessons}`,
  confirmTitle: (lessons: string) => `تخفي ${lessons}؟`,
  confirmBody: "هنسأل يوتيوب تاني الأول. اللي فيديوهاتهم لسه مش موجودة هيختفوا من الموقع، وتقدر تنشرهم بعد كده.",
  hidden: (lessons: string) => `اتخفى ${lessons}.`,
  back: "الفيديوهات رجعت. مفيش حاجة اتخفت.",
};
