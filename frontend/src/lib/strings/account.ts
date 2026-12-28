/** «حسابي» (Account artboard; D7 to D10 of spec 007). */
export const account = {
  edit: "عدّل الاسم",
  complete: "كمّل اسمك الثلاثي عشان تقدر تدخل الاختبارات.",
  locked: "الاسم اتقفل. لتعديله كلّم إدارة الموقع.",
  save: "احفظ الاسم",
  saving: "بيتحفظ…",
  cancel: "إلغاء",
  saved: "الاسم اتحفظ.",
  telegram: {
    title: "تليجرام",
    linked: "مربوط · نتايج اختباراتك بتوصلك هناك",
    unlink: "إلغاء الربط",
    unlinked: "مش مربوط",
    link: "اربط تليجرام",
    dropped: "البوت مبقاش يقدر يبعتلك. اربطه تاني.",
    /** Before the bot's name, which opens it. */
    press: "دوس Start في",
    off: "البوت واقف دلوقتي. نتايجك بتظهر هنا.",
  },
  listening: {
    title: "أكمل الاستماع",
    /** Of the lessons of a series. */
    heard: (heard: number, lessons: number) => `${heard} من ${lessons}`,
    empty: "السلاسل اللي هتسمعها هتظهر هنا.",
    find: "شوف السلاسل",
  },
  devices: { title: "الأجهزة المفتوحة", endAll: "اخرج من كل الأجهزة" },
  password: "غيّر كلمة السر",
  remove: {
    open: "امسح حسابي",
    title: "تمسح حسابك؟",
    body: "اسمك وإيميلك ومحاولات اختباراتك ونتايجك وسماعك هيتمسحوا دلوقتي، ومفيش رجوع. الأسئلة اللي بعتها للشيخ مش مربوطة بالحساب.",
    running: "إنت جوه اختبار دلوقتي. لو مسحت الحساب، الاختبار هيتمسح معاه.",
    password: "كلمة السر",
    wrong: "كلمة السر مش صح.",
    confirm: "امسح حسابي نهائيًا",
    busy: "بنمسح الحساب…",
    done: "حسابك اتمسح.",
  },
};
