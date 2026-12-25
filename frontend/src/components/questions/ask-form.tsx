"use client";

import * as React from "react";
import { Send } from "lucide-react";
import { useHumanCheck, WithHumanCheck } from "@/components/auth/human-check";
import { useLeaveGuard } from "@/components/common/leave-guard";
import { AskCard } from "@/components/questions/ask-card";
import { ChannelChoice } from "@/components/questions/channel-choice";
import { SimilarQuestions } from "@/components/questions/similar-questions";
import { useSite } from "@/components/site-provider";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { askQuestion, type Channel, type Intake } from "@/lib/api/questions";
import { countOf } from "@/lib/formatters/count";
import { slipIn } from "@/lib/questions/email-slip";
import {
  pressOf,
  QUESTION_MAX,
  questionLength,
  refusalOf,
  trackAddress,
  wrongFields,
  type AskFields,
  type Press,
  type Refusal,
  type WrongFields,
} from "@/lib/questions/form";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.public.ask;

/** After leaving the address: long enough that a press on something below is over before anything moves. */
const SLIP_AFTER_MS = 250;

const fieldOrder = ["email", "name", "category", "body"] as const;

/** What a control says about its own mistake. */
const described = (id: string, wrong: string | undefined, always?: string) => ({
  "aria-invalid": wrong ? true : undefined,
  "aria-describedby": [always, wrong ? `${id}-error` : undefined].filter(Boolean).join(" ") || undefined,
});

/**
 * The form of «اسأل الشيخ» (Ask artboard; D1, D3, D5). Whatever goes wrong, what was typed stays. The
 * controls that hold it have no `name`: a form that is sent before the page is ready must not write an
 * address or a question into the page's own address.
 */
export function AskForm({ intake }: { intake: Intake }) {
  const site = useSite();
  const [fields, setFields] = React.useState<Omit<AskFields, "channel">>({ email: "", name: "", category: "", body: "" });
  const [telegram, setTelegram] = React.useState(intake.telegram);
  // As drawn. Without a connection the answer goes by email.
  const [channel, setChannel] = React.useState<Channel>(intake.telegram ? "telegram" : "email");
  const [begun, setBegun] = React.useState(false);
  const [wrong, setWrong] = React.useState<WrongFields>({});
  const [refusal, setRefusal] = React.useState<Refusal | null>(null);
  const [slip, setSlip] = React.useState<string | null>(null);
  const [sending, setSending] = React.useState(false);
  const inFlight = React.useRef(false);
  const press = React.useRef<Press | null>(null);
  const slipTimer = React.useRef<ReturnType<typeof setTimeout>>();
  const card = React.useRef<HTMLDivElement>(null);
  const controls = {
    email: React.useRef<HTMLInputElement>(null),
    name: React.useRef<HTMLInputElement>(null),
    category: React.useRef<HTMLSelectElement>(null),
    body: React.useRef<HTMLTextAreaElement>(null),
  };
  const humanCheck = useHumanCheck("ask", begun);
  const { setDirty, dialog } = useLeaveGuard(words.leave, { links: true });

  // What was typed before the page became interactive is in the fields and nowhere else.
  React.useEffect(() => {
    const typed = Object.fromEntries(fieldOrder.map((name) => [name, controls[name].current?.value ?? ""])) as typeof fields;
    if (Object.values(typed).some(Boolean)) {
      setFields(typed);
      setBegun(true);
    }
    return () => clearTimeout(slipTimer.current);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once, and the refs do not change
  }, []);
  React.useEffect(() => setDirty(fields.body.trim() !== ""), [fields.body, setDirty]);

  const change = (name: (typeof fieldOrder)[number]) => (event: { target: { value: string } }) => {
    const { value } = event.target;
    setFields((now) => ({ ...now, [name]: value }));
    if (name === "email") {
      clearTimeout(slipTimer.current);
      setSlip(null);
    }
  };
  const lookForSlip = () => {
    slipTimer.current = setTimeout(() => setSlip(slipIn(fields.email)), SLIP_AFTER_MS);
  };
  const correct = () => {
    setFields((now) => ({ ...now, email: slip! }));
    setSlip(null);
    controls.email.current?.focus();
  };
  const showWrong = (found: WrongFields) => {
    setWrong(found);
    const first = fieldOrder.find((name) => found[name]);
    if (first) controls[first].current?.focus();
  };

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (inFlight.current) return;
    setRefusal(null);
    const filled = { ...fields, channel };
    const found = wrongFields(filled);
    showWrong(found);
    if (Object.keys(found).length > 0) return;

    inFlight.current = true;
    setSending(true);
    const { id } = (press.current = pressOf(press.current, filled, () => crypto.randomUUID()));
    try {
      const receipt = await humanCheck.send((token) =>
        askQuestion(
          {
            request_id: id,
            email: filled.email,
            name: filled.name.trim() || null,
            category_id: filled.category || null,
            body: filled.body,
            channel,
          },
          token,
        ),
      );
      setDirty(false);
      // A new page in the place of this one: "back" does not lead to a form that was sent, and nothing of
      // Cloudflare's script stands beside the private link (research R4). The button waits for it.
      window.location.replace(trackAddress(receipt));
      return;
    } catch (error) {
      const why = refusalOf(error, intake.daily_limit);
      if ("fields" in why) showWrong(why.fields);
      else setRefusal(why);
      if ("noTelegram" in why) {
        setTelegram(false);
        setChannel("email");
      }
    }
    inFlight.current = false;
    setSending(false);
  }

  const cardShown = refusal !== null && ("closed" in refusal || "limit" in refusal);
  React.useEffect(() => {
    if (cardShown) card.current?.focus();
  }, [cardShown, refusal]);

  const length = questionLength(fields.body);
  const said = refusal === null ? null : "says" in refusal ? refusal.says : "noTelegram" in refusal ? words.noTelegram : null;
  return (
    <>
      {refusal && "closed" in refusal ? <AskCard ref={card} text={refusal.closed || words.closed} /> : null}
      {refusal && "limit" in refusal ? (
        <AskCard ref={card} title={words.limit.title(countOf(refusal.limit, "question"))} text={words.limit.body} />
      ) : null}
      <noscript>
        <p className="rounded-lg border border-border bg-card p-4 text-sm">{words.noScript}</p>
      </noscript>
      {/* A field that gets the focus shows its label too, below the header that stays. */}
      <form className="flex flex-col gap-4 no-js:hidden [&_:is(input,select,textarea)]:scroll-mt-10" onSubmit={submit} onFocus={() => setBegun(true)} noValidate data-testid="ask-form">
        <div>
          <Field label={words.email} htmlFor="ask-email" required error={wrong.email}>
            <Input
              id="ask-email"
              ref={controls.email}
              type="email"
              inputMode="email"
              autoComplete="email"
              dir="ltr"
              required
              placeholder="name@example.com"
              className="text-end"
              value={fields.email}
              onChange={change("email")}
              onBlur={lookForSlip}
              {...described("ask-email", wrong.email)}
            />
          </Field>
          <div role="status">
            {slip ? (
              <button
                type="button"
                onClick={correct}
                className="flex min-h-11 items-center rounded-md text-sm font-medium text-primary underline underline-offset-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <span>
                  {words.slip.before}
                  <bdi dir="ltr">{slip}</bdi>
                  {words.slip.after}
                </span>
              </button>
            ) : null}
          </div>
        </div>
        <div className={cn("grid gap-2.5", intake.categories.length > 0 && "grid-cols-2")}>
          <Field label={words.name} htmlFor="ask-name" optional error={wrong.name} className="min-w-0">
            <Input
              id="ask-name"
              ref={controls.name}
              autoComplete="name"
              value={fields.name}
              onChange={change("name")}
              {...described("ask-name", wrong.name)}
            />
          </Field>
          {intake.categories.length > 0 ? (
            <Field label={words.category} htmlFor="ask-category" optional error={wrong.category} className="min-w-0">
              <Select
                id="ask-category"
                ref={controls.category}
                value={fields.category}
                onChange={change("category")}
                {...described("ask-category", wrong.category)}
              >
                <option value="">{words.choose}</option>
                {intake.categories.map(({ id, name }) => (
                  <option key={id} value={id}>
                    {name}
                  </option>
                ))}
              </Select>
            </Field>
          ) : null}
        </div>
        <Field label={words.question} htmlFor="ask-body" required error={wrong.body}>
          <Textarea
            id="ask-body"
            ref={controls.body}
            rows={5}
            required
            placeholder={words.questionHint}
            value={fields.body}
            onChange={change("body")}
            {...described("ask-body", wrong.body, "ask-body-count")}
          />
          <span
            id="ask-body-count"
            dir="ltr"
            className={cn("self-end text-xs", length > QUESTION_MAX ? "font-medium text-destructive" : "text-muted-foreground")}
          >
            {length} / {QUESTION_MAX}
          </span>
        </Field>
        <SimilarQuestions body={fields.body} />
        {telegram ? <ChannelChoice bot={strings.public.about.bot(site.sheikhShortName)} value={channel} onChange={setChannel} /> : null}
        {said ? <Alert tone="error" title={said} /> : null}
        <WithHumanCheck box={humanCheck.box}>
          <Button type="submit" variant="gold" size="lg" className="w-full" disabled={sending}>
            <Send strokeWidth={1.75} aria-hidden />
            {sending ? words.sending : words.send}
          </Button>
        </WithHumanCheck>
      </form>
      {dialog}
    </>
  );
}
