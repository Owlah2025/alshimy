# PROJECT_VISION — Official website of Sheikh Ahmed bin Ali Al-Shimi

> Status: Draft v0.1 · 2026-12-18 · Owner: Ahmed
> Domain: `alshimy.com` (available; see PRD OQ-1)
> Language of these docs: English (for coding agents). All UI copy is Arabic.
> Tags used across docs: **[PROPOSAL]** = suggested default, change freely · **[ASSUMPTION OQ-n]** = waiting on an open question in `PRD.md §9`.

---

## 1. One-liner

A calm, content-first Arabic website for Sheikh Ahmed bin Ali Al-Shimi that:

- hosts his **series (سلاسل الشروحات)**, **standalone lectures and admonitions (محاضرات متفرقة ومواعظ)** in **video + audio or audio only**,
- shows his **live stream** on the homepage the moment it starts ("الشيخ الشيمي مباشر الآن"), and a series promo otherwise,
- lets students of his lessons at **Masjid Al-Dafrawi (مسجد الدفراوي)** take an **optional exam** after each series, earning a **certificate (شهادة)** or an **ijazah (إجازة)** approved individually by name, as a PDF,
- moves people's questions off his personal WhatsApp into an orderly **"اسأل الشيخ"** inbox, with answers delivered by **email or the Al-Shimi Telegram bot**.

## 2. Problem

1. **Scattered content.** Lessons live on YouTube, Telegram, Facebook and loose audio files. There is no single organized home, and series order and context get lost.
2. **No closure for students.** Students who attend a full series at the mosque have no way to consolidate and test what they learned, or to receive recognition.
3. **WhatsApp overload.** Many people send questions to the sheikh's personal WhatsApp. This is interruptive, unordered, repetitive (the same question answered many times), and the answers are not reusable by others.
4. **Missed live streams.** People don't know when or where the sheikh is live.

## 3. Vision

The single, trusted home of the sheikh's knowledge. It is quiet and easy on the eye, organized by Islamic science (علم), quick to listen to on a phone, and it respects the sheikh's time: answering a question or approving an ijazah takes a few taps on a phone, whether the sheikh does it or a supervisor acting for him.

## 4. Audiences

| Audience | What they need |
|---|---|
| **Mosque students** (طلاب درس مسجد الدفراوي) | Follow a series in order, catch up on missed lessons, take the exam, get a certificate or ijazah |
| **Online listeners** | Browse by علم, listen audio-only on mobile, resume where they stopped, download audio |
| **Askers** (السائلون) | Send a question without creating an account; receive the answer by email or Telegram; check status via a tracking link |
| **Admins** (max 4, all with the same full permissions: the sheikh, a supervisor acting for him, or Ahmed) | Manage content and YouTube imports; answer questions quickly (text, voice note, or a link to an existing lesson) and decide whether an answer can be published; build exams; approve or reject each ijazah by name; run the live hero |
| **Ahmed** | The only admin until handover; later reuses the same product for other sheikhs |

## 5. Goals (MVP)

- **G1 — One organized archive.** Every series and standalone item has an order, date, duration, and video and/or audio, and is browsable by علم.
- **G2 — Live first.** When the sheikh goes live on YouTube, the homepage switches to the live player automatically within about 2 minutes. Facebook and Telegram lives go up with one admin switch.
- **G3 — Questions leave WhatsApp.** Public intake with daily limits, a mobile-first admin inbox, delivery by email or Telegram, and a curated public Q&A archive.
- **G4 — Optional assessment.** One exam per series, plus a certificate or ijazah PDF with the student's full (three-part) name.
- **G5 — Reuse Gradex.** Build only what's missing and drop what isn't needed.
- **G6 — Generalizable.** Built single-tenant now, with no sheikh-specific data hardcoded, so it can serve other sheikhs later.

## 6. Success signals [PROPOSAL — to agree]

- Share of the sheikh's questions arriving through the site rather than WhatsApp, after 3 months.
- Monthly listeners and plays, and returning listeners.
- Exam participation for each completed series.
- Admin UI time per answered question: target under 2 minutes.

## 7. Non-goals (MVP)

- No payments, subscriptions or paid content. Everything is free.
- No comments, forums or public user profiles.
- No native mobile apps. The site is responsive web only.
- No English UI.
- No WhatsApp integration (the official API charges per message).
- No content protection or DRM on our own media. Audio downloads are allowed.
- No multi-tenant code yet. The generalization path is documented in `ARCHITECTURE.md §12`.
- No automatic copying of YouTube videos or audio into our storage.

## 8. Principles

1. **Content first, calm design.** A simple, comfortable look with a subtle Islamic geometric pattern. Details go in `DESIGN_SYSTEM.md` (pending session).
2. **The sheikh's time is the scarcest resource.** Every answering and approval flow is mobile-first and takes as few taps as possible.
3. **Reuse before build.** Gradex is the base.
4. **Free and open knowledge.** No login to watch, listen, download or read. Accounts exist only for exams, progress and awards.
5. **Religious decisions stay with the sheikh's team.** Only admins (the sheikh or a supervisor acting for him) answer questions and approve an ijazah, and every answer and approval records which admin did it.
6. **Privacy.** Askers' names and emails are never published.
7. **Config, not code.** Identity, links and external IDs live in settings.

## 9. Reference sites

| Site | Take | Improve on |
|---|---|---|
| adelelsayd.com (style reference) | Navigation by علم; featured series with a "متجدد" (ongoing) badge; books; "contact the sheikh" | Its series pages are one long list (≈350 lessons) with no duration or date; audio is embedded from Google Drive; share buttons are dead; there is no search |
| salahghanem.com | Biography, transcripts, short clips, live "radio", search, a "report a problem" form | Visual clutter |
| binbaz.org.sa | Categorized fatwas, favorites, mobile apps | — |

## 10. Document set

| File | Status |
|---|---|
| `PROJECT_VISION.md` | this file |
| `PRD.md` | pages, features, phases, milestones, open questions |
| `BUSINESS_RULES.md` | numbered rules (content, YouTube, live, accounts, questions, exams, awards, roles) |
| `ARCHITECTURE.md` | Gradex reuse map, components, data model, integrations, deployment |
| `OPERATIONS_COSTS.md` | services, prices, monthly scenarios, accounts checklist |
| `DESIGN_SYSTEM.md` | pending — dedicated design session (colors, type, pattern, components) |
