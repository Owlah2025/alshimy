"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { SegmentedList, SegmentedTrigger } from "@/components/ui/segmented";
import { Tabs, TabsContent } from "@/components/ui/tabs";
import { listening, offeredPosition } from "@/lib/player/listening-store";
import { isRunning } from "@/lib/player/machine";
import { strings } from "@/lib/strings";
import { AudioPanel } from "./audio-panel";
import { useLessonAudio, usePlayer, type LessonTrack } from "./player-provider";
import { YouTubeFrame } from "./youtube-frame";

const words = strings.public.lesson;

/**
 * The recording of a lesson (Lesson and LessonDesktop artboards): the video first, with a switch to «صوت
 * فقط»; with only one of the two, that one without a switch (FR-015). A lesson that was left in the middle
 * of its sound opens on the sound, ready to go on (US3 scenario 2). One thing plays at a time: a sound that
 * starts closes the video, and a video that starts pauses the sound (FR-018), whichever lesson it is.
 */
export function MediaSwitch({
  title,
  youtubeID,
  duration,
  audio: track,
}: {
  title: string;
  youtubeID: string | null;
  duration: number | null;
  audio: LessonTrack | null;
}) {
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
  React.useEffect(() => {
    if (id !== undefined && offeredPosition(listening.all()[id]) !== null) setView("audio");
  }, [id]);

  const video = youtubeID ? (
    <YouTubeFrame
      id={youtubeID}
      title={title}
      duration={duration}
      started={videoStarted}
      onStart={() => {
        player.pause();
        setVideoStarted(true);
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
