import type { Channel } from "@/lib/api/questions";
import { strings } from "@/lib/strings";

const words = strings.public.ask.channel;

/** «استلم الرد على» (Ask artboard): two cards, one of them chosen. */
export function ChannelChoice({ bot, value, onChange }: { bot: string; value: Channel; onChange: (value: Channel) => void }) {
  const choices: { value: Channel; label: string; hint: string }[] = [
    { value: "email", label: words.email, hint: words.emailHint },
    { value: "telegram", label: words.telegram, hint: words.telegramHint(bot) },
  ];
  return (
    <fieldset className="flex min-w-0 flex-col gap-2">
      <legend className="mb-2 text-sm font-semibold">{words.title}</legend>
      {choices.map((choice) => (
        <label
          key={choice.value}
          className="relative flex cursor-pointer items-center gap-3 rounded-[10px] border border-input bg-card px-3.5 py-3 has-[:checked]:border-primary has-[:checked]:shadow-[inset_0_0_0_1px_hsl(var(--primary))] has-[:focus-visible]:outline has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-ring"
        >
          <input
            type="radio"
            name="channel"
            value={choice.value}
            checked={value === choice.value}
            onChange={() => onChange(choice.value)}
            aria-describedby={`channel-${choice.value}-hint`}
            className="peer absolute inset-0 size-full cursor-pointer opacity-0"
          />
          <span
            aria-hidden
            className="flex size-5 shrink-0 items-center justify-center rounded-full border-2 border-muted-foreground peer-checked:border-primary [&>span]:hidden peer-checked:[&>span]:block"
          >
            <span className="size-2.5 rounded-full bg-primary" />
          </span>
          <span className="flex min-w-0 flex-col">
            <span className="text-[15px] font-semibold">{choice.label}</span>
            <span id={`channel-${choice.value}-hint`} className="text-[13px] leading-[1.6] text-muted-foreground">
              {choice.hint}
            </span>
          </span>
        </label>
      ))}
    </fieldset>
  );
}
