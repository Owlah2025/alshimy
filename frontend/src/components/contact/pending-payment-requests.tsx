"use client";

import * as React from "react";
import { MessageCircle } from "lucide-react";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { listStudentPurchaseRequests, type PurchaseRequest } from "@/lib/api/access";
import { ProblemError } from "@/lib/api/problem";
import { formatFils } from "@/lib/formatters/currency";
import { useLocale } from "@/lib/i18n/locale-provider";
import { V3Badge, type V3BadgeTone } from "@/components/v3/v3-badge";
import { pendingHandoffURL } from "./contact-state";

type LoadState =
  | { kind: "loading" }
  | { kind: "ready"; requests: PurchaseRequest[] }
  | { kind: "failed" }
  | { kind: "anonymous" };

/**
 * The Student's requests still waiting for payment, each with its WhatsApp
 * link (D-117).
 *
 * This is the recovery path: a Student whose WhatsApp never opened, who closed
 * it, or who switched devices can come back here and continue. The link is the
 * one the server built for that request. Nothing here changes a request —
 * opening WhatsApp is not payment, and only an Admin confirmation grants access.
 * With nothing waiting, the section renders nothing.
 */
export function PendingPaymentRequests() {
  const { locale, t } = useLocale();
  const labels = t.contact;
  const [state, setState] = React.useState<LoadState>({ kind: "loading" });

  const load = React.useCallback(async () => {
    setState({ kind: "loading" });
    try {
      const result = await listStudentPurchaseRequests(locale);
      setState({ kind: "ready", requests: result?.purchase_requests ?? [] });
    } catch (caught) {
      setState(caught instanceof ProblemError && caught.problem.status === 401 ? { kind: "anonymous" } : { kind: "failed" });
    }
  }, [locale]);

  React.useEffect(() => {
    void load();
  }, [load]);

  if (state.kind === "loading" || state.kind === "anonymous") return null;
  if (state.kind === "failed") {
    return (
      <div className="mt-6">
        <Alert tone="error" title={labels.pendingPaymentsLoadFailed}>
          <Button type="button" variant="outline" size="sm" className="mt-2" onClick={() => void load()}>
            {labels.retry}
          </Button>
        </Alert>
      </div>
    );
  }

  if (state.requests.length === 0) return null;
  const anyWaiting = state.requests.some((request) => pendingHandoffURL(request));

  return (
    // The V3 prototype's Orders card (screen 34): every request the Student made, at the price it was
    // offered, with what was confirmed received. A request still waiting for payment keeps its
    // WhatsApp handoff (D-117) in its own row.
    <section
      className="overflow-hidden rounded-lg border border-border bg-card shadow-sm"
      aria-labelledby="pending-payments-title"
      data-testid="student-orders"
    >
      <div className="border-b border-border px-[18px] py-3.5">
        <h2 id="pending-payments-title" className="font-display text-[1.15rem] font-bold text-foreground">
          {labels.ordersTitle}
        </h2>
        {anyWaiting ? <p className="mt-0.5 text-sm text-muted-foreground">{labels.pendingPaymentsBody}</p> : null}
      </div>
      <div
        aria-hidden="true"
        className="hidden grid-cols-[minmax(8rem,13rem)_minmax(0,1fr)_7.5rem_7.5rem_minmax(9rem,auto)] gap-4 border-b border-border px-[18px] py-2.5 text-[0.8rem] font-semibold text-muted-foreground md:grid"
      >
        <span>{labels.ordersColReference}</span>
        <span>{labels.ordersColItem}</span>
        <span>{labels.ordersColOffered}</span>
        <span>{labels.ordersColPaid}</span>
        <span>{labels.ordersColStatus}</span>
      </div>
      <ul className="divide-y divide-border">
        {state.requests.map((request) => {
          const handoff = pendingHandoffURL(request);
          const status = orderStatus(request.state, labels);
          const title =
            request.bundle_title || (request.target_kind === "SECTION" && request.section_title) || request.course_title;
          const context = request.target_kind === "SECTION" && request.section_title ? request.course_title : null;
          return (
            <li
              key={request.id}
              className="grid gap-x-4 gap-y-1.5 px-[18px] py-3.5 md:grid-cols-[minmax(8rem,13rem)_minmax(0,1fr)_7.5rem_7.5rem_minmax(9rem,auto)] md:items-center"
              data-testid={handoff ? "pending-payment-request" : "student-order"}
            >
              <span className="min-w-0 text-sm text-muted-foreground">
                <span className="md:sr-only">{labels.referenceLabel}: </span>
                <bdi dir="ltr" className="break-all font-mono text-[0.82rem] font-semibold text-foreground">
                  {request.reference}
                </bdi>
              </span>
              <span className="min-w-0">
                <span className="block font-semibold text-foreground">
                  <bdi>{title}</bdi>
                </span>
                {context ? (
                  <span className="block text-[0.85rem] text-muted-foreground">
                    <bdi>{context}</bdi>
                  </span>
                ) : null}
              </span>
              <span className="text-sm">
                <span className="text-muted-foreground md:sr-only">{labels.ordersColOffered}: </span>
                <bdi dir="ltr" className="font-mono font-semibold text-foreground">
                  {formatFils(request.price_minor_units, locale)}
                </bdi>
              </span>
              <span className="text-sm">
                <span className="text-muted-foreground md:sr-only">{labels.ordersColPaid}: </span>
                <bdi dir="ltr" className="font-mono font-semibold text-foreground">
                  {typeof request.amount_received_minor_units === "number"
                    ? formatFils(request.amount_received_minor_units, locale)
                    : "—"}
                </bdi>
              </span>
              <span className="flex flex-wrap items-center gap-2">
                <V3Badge tone={status.tone}>{status.label}</V3Badge>
                {handoff ? (
                  <Button asChild size="sm" className="shrink-0">
                    <a href={handoff} target="_blank" rel="noopener noreferrer" data-testid="pending-payment-request-link">
                      <MessageCircle aria-hidden className="size-4" />
                      {labels.continueWhatsApp}
                    </a>
                  </Button>
                ) : null}
              </span>
            </li>
          );
        })}
      </ul>
      {anyWaiting ? (
        <p className="border-t border-border px-[18px] py-3 text-xs leading-5 text-muted-foreground">{labels.handoffNote}</p>
      ) : null}
    </section>
  );
}

function orderStatus(
  state: PurchaseRequest["state"],
  labels: ReturnType<typeof useLocale>["t"]["contact"],
): { tone: V3BadgeTone; label: string } {
  switch (state) {
    case "WAITING_PAYMENT":
      return { tone: "changes", label: labels.orderStateWaiting };
    case "INVITATION_CREATED":
      return { tone: "info", label: labels.orderStateInvitation };
    case "ACCESS_GRANTED":
      return { tone: "live", label: labels.orderStateGranted };
    default:
      return { tone: "draft", label: labels.orderStateCancelled };
  }
}
