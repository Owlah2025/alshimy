"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { SegmentedList, SegmentedTrigger } from "@/components/ui/segmented";
import { Tabs, TabsContent } from "@/components/ui/tabs";
import type { PublicItem } from "@/lib/api/public-types";
import { listening, opensOnSound } from "@/lib/player/listening-store";
import { isRunning } from "@/lib/player/machine";
import { countPlay } from "@/lib/player/plays";
import { strings } from "@/lib/strings";
import { AudioPanel } from "./audio-panel";
import { useLessonAudio, usePlayer, type LessonTrack } from "./player-provider";
import type { FilmTrack } from "./use-film";
import { VideoPanel } from "./video-panel";
import { YouTubeFrame } from "./youtube-frame";

const words = strings.public.lesson;

/**
 * The recording of a lesson (Lesson and LessonDesktop artboards): the video first, with a switch to «صوت
 * فقط»; with only one of the two, that one without a switch (FR-015). A lesson that was left in the middle
 * opens on what was used last, ready to go on (US3 scenario 2). One thing plays at a time: a sound that
 * starts closes the video, and a video that starts pauses the sound (FR-018), whichever lesson it is. «صوت
 * فقط» takes over from our own film (spec 005, FR-028).
 */
export function MediaSwitch({
  lesson,
  video: source,
  audio: file,
}: {
  /** The lesson with its own length, without a word about its media. */
  lesson: Omit<LessonTrack, "url" | "medium" | "oneRecording">;
  video: PublicItem["video"];
  audio: PublicItem["audio"];
}) {
  const own = source?.source === "own" ? source : null;
  const oneRecording = own?.sound_is_from_video ?? false;
  const track = React.useMemo<LessonTrack | null>(
    () => file && { ...lesson, url: file.url, medium: "audio", oneRecording },
    [lesson, file, oneRecording],
  );
  const film = React.useMemo<FilmTrack | null>(
    () => own && { ...lesson, url: own.url, levels: own.levels, duration: own.duration_sec, medium: "video", oneRecording },
    [lesson, own, oneRecording],
  );
  const player = usePlayer();
  const running = isRunning(player.state);
  // Back on the page of the lesson that is being heard: its controls are what the visitor looks for.
  const [view, setView] = React.useState(running && track && player.state.track?.id === track.id ? "audio" : "video");
  const [videoStarted, setVideoStarted] = React.useState(false);
  React.useEffect(() => {
    if (running) setVideoStarted(false);
  }, [running]);
  // Read after the first render, because the server does not know what this device remembers.
  const id = track?.id;
  const hasFilm = film !== null;
  React.useEffect(() => {
    if (id !== undefined && opensOnSound(listening.all()[id], hasFilm ? { soundIsFromVideo: oneRecording } : null)) setView("audio");
  }, [id, hasFilm, oneRecording]);

  const video = film ? (
    <VideoPanel key={film.id} film={film} hasSound={track !== null} />
  ) : source?.source === "youtube" ? (
    <YouTubeFrame
      id={source.youtube_id}
      title={lesson.title}
      duration={lesson.duration}
      started={videoStarted}
      onStart={() => {
        player.pause();
        setVideoStarted(true);
        // YouTube's player does not tell us when it begins, so the press counts.
        countPlay(lesson.id);
      }}
    />
  ) : null;
  const sound = track ? <LessonAudio track={track} /> : null;

  if (!video && !sound) return <p className="rounded-lg border border-border bg-card p-4 text-muted-foreground">{words.noMedia}</p>;
  if (!video || !track) return video ?? sound;
  return (
    <Tabs
      value={view}
      onValueChange={(next) => {
        if (next === "audio") player.listenInstead(track);
        setView(next);
        setVideoStarted(false);
      }}
    >
      <SegmentedList aria-label={words.view} className="lg:w-[280px] no-js:hidden">
        <SegmentedTrigger value="video">{words.video}</SegmentedTrigger>
        <SegmentedTrigger value="audio">{words.audio}</SegmentedTrigger>
      </SegmentedList>
      <TabsContent value="video" className="mt-3 lg:mt-3.5">
        {video}
        <noscript>
          <audio controls preload="none" src={track.url} className="w-full" />
        </noscript>
      </TabsContent>
      <TabsContent value="audio" className="mt-3 lg:mt-3.5">
        {sound}
      </TabsContent>
    </Tabs>
  );
}

function LessonAudio({ track }: { track: LessonTrack }) {
  const { state, next, startNext } = usePlayer();
  const router = useRouter();
  const offer = next && state.track?.id === track.id ? next : null;
  return (
    <AudioPanel
      audio={useLessonAudio(track)}
      url={track.url}
      next={
        offer && {
          title: offer.title,
          onPlay: () => {
            startNext();
            router.push(offer.href);
          },
        }
      }
    />
  );
}
