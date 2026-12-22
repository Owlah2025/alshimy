"use client";

import * as React from "react";
import { SegmentedList, SegmentedTrigger } from "@/components/ui/segmented";
import { Tabs, TabsContent } from "@/components/ui/tabs";
import { isRunning, type Track } from "@/lib/player/machine";
import { strings } from "@/lib/strings";
import { AudioPanel } from "./audio-panel";
import { useAudio } from "./use-audio";
import { YouTubeFrame } from "./youtube-frame";

const words = strings.public.lesson;

/**
 * The recording of a lesson (Lesson and LessonDesktop artboards): the video first, with a switch to «صوت
 * فقط»; with only one of the two, that one without a switch (FR-015). One thing plays at a time: a sound
 * that starts closes the video, and a video that starts pauses the sound (FR-018).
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
  audio: Track | null;
}) {
  const audio = useAudio();
  const [view, setView] = React.useState("video");
  const [videoStarted, setVideoStarted] = React.useState(false);
  const running = isRunning(audio.state);

  const { load } = audio;
  React.useEffect(() => {
    if (track) load(track);
  }, [load, track]);
  React.useEffect(() => {
    if (running) setVideoStarted(false);
  }, [running]);

  const video = youtubeID ? (
    <YouTubeFrame
      id={youtubeID}
      title={title}
      duration={duration}
      started={videoStarted}
      onStart={() => {
        audio.pause();
        setVideoStarted(true);
      }}
    />
  ) : null;
  const sound = track ? <AudioPanel audio={audio} url={track.url} /> : null;

  if (!video && !sound) return <p className="rounded-lg border border-border bg-card p-4 text-muted-foreground">{words.noMedia}</p>;
  return (
    <>
      {video && track ? (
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
      ) : (
        (video ?? sound)
      )}
      <audio {...audio.element} data-testid="audio" />
    </>
  );
}
