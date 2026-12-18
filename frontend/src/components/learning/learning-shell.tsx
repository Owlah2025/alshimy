"use client";

import * as React from "react";
import { History, Layers, Store, UserRound, Wallet } from "lucide-react";
import { AppSidebarShell, type SidebarGroup } from "@/components/layout/app-sidebar";
import type { ShellLabels } from "./learning-label-sets";

/**
 * The frame every Student learning screen sits in.
 *
 * # ONE SIDEBAR FOR EVERY ROLE (D-119 item 13)
 *
 * Students, Instructors and Admins now share one frame: the unified sidebar, icon-first at the
 * reading edge, widening over the page on hover or focus, pinnable, and a drawer on phones. The
 * Student's entries are the learning destinations this frame always offered — My courses first,
 * then history, profile, the catalogue (the store, where everything a Student does not own lives),
 * and the start of the product — and the sidebar's own rows carry language, theme and sign out.
 *
 * # WHY NOT THE PUBLIC HEADER
 *
 * `Navbar` is the site header, and its primary navigation is the landing page's own anchors —
 * `#courses`, `#why`, `#faq`. Rendered over `/learn/...` those resolve to nothing. A Student inside
 * a Course needs the way back to their Courses, the language and theme they read in, and the way out
 * of the session — exactly what the sidebar carries.
 *
 * The marketing footer is deliberately absent from the learning screens: a Student who is signed in
 * and working through a Course is not being persuaded to sign up.
 */
export function LearningShell({
  locale,
  dir,
  labels,
  children,
}: {
  locale: "ar" | "en";
  dir: "ltr" | "rtl";
  labels: ShellLabels;
  children: React.ReactNode;
}) {
  // The V3 prototype's Student sidebar (D-119 item 13) leads; the existing account pages the
  // prototype did not redesign follow under their own heading. The brand mark is the way home.
  const groups: SidebarGroup[] = [
    {
      key: "learn",
      heading: labels.learnGroup,
      entries: [
        { key: "myCourses", href: `/${locale}/learn/dashboard`, label: labels.myLearning, icon: Layers },
        { key: "catalogue", href: `/${locale}/catalog`, label: labels.catalogue, icon: Store },
        { key: "purchases", href: `/${locale}/access`, label: labels.purchases, icon: Wallet },
      ],
    },
    {
      key: "account",
      heading: labels.accountGroup,
      entries: [
        { key: "history", href: `/${locale}/learn/history`, label: labels.learningHistory, icon: History },
        { key: "profile", href: `/${locale}/learn/profile`, label: labels.myProfile, icon: UserRound },
      ],
    },
  ];

  return (
    <AppSidebarShell
      navLabel={labels.learningNavigation}
      testID="learning-sidebar"
      dir={dir}
      groups={groups}
    >
      {/* The direction is declared on the reading surface as well as on the frame. `main` is what
          the learning suites read it from, and it is the element whose contents the value is
          actually about. */}
      <main id="main" dir={dir} tabIndex={-1} className="flex-1 outline-none">
        {children}
      </main>
    </AppSidebarShell>
  );
}
