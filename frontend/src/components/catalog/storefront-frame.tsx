"use client";

import * as React from "react";
import { Navbar } from "@/components/layout/navbar";
import { Footer } from "@/components/layout/footer";
import { Container } from "@/components/layout/container";
import { LearningShell } from "@/components/learning/learning-shell";
import { shellLabels } from "@/components/learning/learning-label-sets";
import { courseOwnership, type CourseOwnership } from "@/components/learning/course-ownership";
import { requestLearningDashboard } from "@/lib/api/learning";
import { useSessionView } from "@/lib/identity/use-session";
import { useLocale } from "@/lib/i18n/locale-provider";

type Storefront = {
  /** True when the store is drawn inside the Student workspace rather than the public site. */
  workspace: boolean;
  /** What the signed-in Student already owns of each Course, by Course id. Empty for a visitor. */
  ownership: ReadonlyMap<string, CourseOwnership>;
};

const StorefrontContext = React.createContext<Storefront>({ workspace: false, ownership: new Map() });

export function useStorefront(): Storefront {
  return React.useContext(StorefrontContext);
}

/**
 * The store's frame (V3 prototype screens 23–24, D-119 item 13).
 *
 * A signed-in Student browses the store inside their own workspace, with the same sidebar as My
 * learning and Purchases, and each Course says what they already own of it. A visitor — and every
 * server render, which knows no session — gets the public site's header and footer, so the
 * catalogue a search engine or a first-time visitor reads is unchanged.
 *
 * Ownership is read from the Student's own dashboard, the same server-decided scope My learning
 * shows; it labels the cards and grants nothing.
 */
export function StorefrontFrame({ children }: { children: React.ReactNode }) {
  const session = useSessionView();
  const { locale, dir, t } = useLocale();
  const student = session?.role === "STUDENT";
  const [ownership, setOwnership] = React.useState<ReadonlyMap<string, CourseOwnership>>(new Map());

  React.useEffect(() => {
    if (!student) {
      setOwnership(new Map());
      return;
    }
    let live = true;
    requestLearningDashboard(locale)
      .then((dashboard) => {
        if (!live) return;
        const owned = new Map<string, CourseOwnership>();
        for (const course of dashboard.courses) {
          if (course.learning_status !== "active") continue;
          const value = courseOwnership(course.access, t.learning);
          if (value) owned.set(course.course_id, value);
        }
        setOwnership(owned);
      })
      // The labels are a courtesy; a store that cannot read them still sells.
      .catch(() => live && setOwnership(new Map()));
    return () => {
      live = false;
    };
  }, [student, locale, t.learning]);

  if (student) {
    return (
      <StorefrontContext.Provider value={{ workspace: true, ownership }}>
        <LearningShell locale={locale} dir={dir} labels={shellLabels(t)}>
          <div className="mx-auto w-full max-w-[1240px] px-4 pb-[72px] pt-4 md:px-7 md:pb-16 md:pt-5">{children}</div>
        </LearningShell>
      </StorefrontContext.Provider>
    );
  }

  return (
    <StorefrontContext.Provider value={{ workspace: false, ownership }}>
      <Navbar />
      <main id="main" tabIndex={-1} className="py-10 outline-none">
        <Container>{children}</Container>
      </main>
      <Footer />
    </StorefrontContext.Provider>
  );
}
