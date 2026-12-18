"use client";

import { formatterLocale } from "@/lib/formatters/datetime";
import * as React from "react";
import {
  cancelPurchaseRequest,
  confirmPurchaseRequestPayment,
  listAdminPurchaseRequests,
  type PurchaseRequest,
  type PurchaseRequestState,
} from "@/lib/api/access";
import { describeApiError } from "@/lib/api/api-error";
import { isExpiryRequired } from "@/lib/api/access-problems";
import { PriceDisplay } from "@/components/catalog/price-display";
import { formatDate } from "@/lib/i18n/format";
import { useLocale } from "@/lib/i18n/locale-provider";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorState } from "@/components/common/error-state";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { AdminRequestContact } from "@/components/contact/admin-contact";
import { LoadingState } from "@/components/common/loading-state";
import { StatusBadge } from "@/components/common/status-badge";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableContainer,
  TableHead,
  TableHeaderCell,
  TableRow,
} from "@/components/ui/table";
import { WorkspaceSection } from "@/components/layout/workspace-page";
import { formatFils, parseKwdToFils } from "@/lib/formatters/currency";

/** Mirrors access.MaxAmountReceivedMinorUnits: 10,000 KWD in fils. */
const maxAmountReceivedFils = 10_000_000;

/**
 * The manual purchase queue.
 *
 * # THE THING THIS SCREEN MUST NOT PRETEND
 *
 * Gradex takes no money. A Student asks for a Course, pays somewhere the product cannot see, and an
 * Administrator records that it happened. "Confirm payment" is therefore a statement about the
 * world, not a transaction — the confirmation says so in as many words, because a button that reads
 * like a payment control on a screen that settles nothing is the single most dangerous sentence
 * this workspace could contain.
 *
 * The reference, not the identifier, is how a request is named. `reference` is a short code the
 * Student was given and can quote; the row's `id` exists only to call the API with.
 */

const TONE: Record<PurchaseRequestState, "default" | "accent" | "success" | "neutral"> = {
  WAITING_PAYMENT: "accent",
  INVITATION_CREATED: "default",
  ACCESS_GRANTED: "success",
  CANCELLED: "neutral",
};

type Pending = { kind: "confirm" | "cancel"; request: PurchaseRequest };

/** The prototype's three views of the queue (screen 39). Cancelled requests appear under All only. */
type View = "pending" | "done" | "all";

export function inPurchaseView(state: PurchaseRequestState, view: View): boolean {
  if (view === "pending") return state === "WAITING_PAYMENT";
  if (view === "done") return state === "INVITATION_CREATED" || state === "ACCESS_GRANTED";
  return true;
}

export function PurchaseRequestsPanel({
  onExpiryRequired,
}: {
  /**
   * Called when a confirmation was refused because the Course has no access expiry yet, with the
   * Course to set it on (undefined for a Bundle, whose refusing member the server does not name).
   */
  onExpiryRequired?: (courseId: string | undefined) => void;
} = {}) {
  const { locale, t } = useLocale();
  const copy = t.adminAccess.purchases;
  const contactCopy = t.contact;
  // D-117: requests with no usable WhatsApp number — neither captured on the
  // request nor on the Student's profile — are the ones nobody can follow up.
  const [contact, setContact] = React.useState<"" | "AVAILABLE" | "MISSING">("");

  const [requests, setRequests] = React.useState<PurchaseRequest[]>([]);
  const [query, setQuery] = React.useState("");
  // Every request is listed until the operator narrows the view, so a request that just changed
  // state stays where the operator was looking.
  const [view, setView] = React.useState<View>("all");
  // What the listed rows were actually filtered by, so the empty state can tell "nothing to do"
  // apart from "nothing matched what you typed".
  const [appliedQuery, setAppliedQuery] = React.useState("");
  const [state, setState] = React.useState<"loading" | "ready" | "failed">("loading");
  const [notice, setNotice] = React.useState<{ tone: "success" | "error"; text: string } | null>(
    null,
  );
  const [pending, setPending] = React.useState<Pending | null>(null);
  const [busy, setBusy] = React.useState(false);
  // D-119: the amount actually received. Empty means the quoted price arrived.
  const [received, setReceived] = React.useState("");
  const [note, setNote] = React.useState("");
  React.useEffect(() => {
    setReceived("");
    setNote("");
  }, [pending]);
  const receivedFils = received.trim() === "" ? null : parseKwdToFils(received);
  // The server refuses anything above 10,000 KWD (D-119 review); say so before the request.
  const receivedInvalid =
    received.trim() !== "" && (receivedFils === null || receivedFils > maxAmountReceivedFils);
  const receivedDiffers =
    pending?.kind === "confirm" && receivedFils !== null && receivedFils !== pending.request.price_minor_units;
  const noteMissing = receivedDiffers && note.trim() === "";

  const load = React.useCallback(
    async (search: string) => {
      setState("loading");
      try {
        const result = await listAdminPurchaseRequests({ query: search, contact: contact || undefined }, locale);
        setRequests(result?.purchase_requests ?? []);
        setAppliedQuery(search);
        setState("ready");
      } catch {
        setState("failed");
      }
    },
    [contact, locale],
  );

  // The listing is locale-invariant except for the Course title the server resolves, so it is read
  // once per locale and not on every keystroke.
  React.useEffect(() => {
    void load("");
  }, [load]);

  /**
   * Carries out whichever decision was confirmed. One path for both, so both call the API exactly
   * once and both report what the server actually answered.
   */
  const act = async () => {
    if (!pending || busy) return;
    setBusy(true);
    setNotice(null);
    try {
      if (pending.kind === "confirm") {
        await confirmPurchaseRequestPayment(
          pending.request.id,
          locale,
          undefined,
          receivedFils !== null ? { amountMinorUnits: receivedFils, note: note.trim() || undefined } : undefined,
        );
        setNotice({ tone: "success", text: pending.request.target_kind === "BUNDLE" ? copy.bundleConfirmed : copy.confirmed });
      } else {
        await cancelPurchaseRequest(pending.request.id, locale);
        setNotice({ tone: "success", text: copy.cancelled });
      }
      await load(appliedQuery);
    } catch (cause) {
      if (pending.kind === "confirm" && isExpiryRequired(cause)) {
        const bundle = pending.request.target_kind === "BUNDLE";
        setNotice({ tone: "error", text: bundle ? copy.bundleExpiryRequired : copy.expiryRequired });
        onExpiryRequired?.(bundle ? undefined : pending.request.course_id);
      } else {
        setNotice({ tone: "error", text: describeApiError(cause, locale) });
      }
    } finally {
      setBusy(false);
      setPending(null);
    }
  };

  const shown = requests.filter((request) => inPurchaseView(request.state, view));

  return (
    <WorkspaceSection
      title={copy.title}
      description={copy.lead}
      testID="purchase-requests"
      actions={
        <form
          className="flex flex-wrap items-center gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            void load(query);
          }}
        >
          <label className="sr-only" htmlFor="purchase-request-search">
            {copy.searchLabel}
          </label>
          <Input
            id="purchase-request-search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={copy.searchPlaceholder}
            className="w-56"
          />
          <Button type="submit" variant="outline" size="sm">
            {copy.search}
          </Button>
          <label className="sr-only" htmlFor="purchase-request-contact">
            {contactCopy.requestsFilterLabel}
          </label>
          <Select
            id="purchase-request-contact"
            controlSize="sm"
            className="w-48"
            value={contact}
            onChange={(event) => setContact(event.target.value as "" | "AVAILABLE" | "MISSING")}
            data-testid="purchase-request-contact-filter"
          >
            <option value="">{contactCopy.requestsFilterAll}</option>
            <option value="MISSING">{contactCopy.requestsFilterMissing}</option>
            <option value="AVAILABLE">{contactCopy.requestsFilterAvailable}</option>
          </Select>
        </form>
      }
    >
      {notice ? (
        <div className="mb-4" data-testid="purchase-request-notice" data-tone={notice.tone}>
          {notice.tone === "error" ? (
            <ErrorState title={notice.text} />
          ) : (
            <p role="status" className="text-sm font-semibold text-foreground">
              {notice.text}
            </p>
          )}
        </div>
      ) : null}

      {state === "loading" ? (
        <LoadingState label={copy.loading} testID="purchase-requests-loading" />
      ) : null}
      {state === "failed" ? (
        <ErrorState
          title={copy.loadFailed}
          retryLabel={copy.retry}
          onRetry={() => void load(appliedQuery)}
          testID="purchase-requests-failed"
        />
      ) : null}
      {state === "ready" && requests.length > 0 ? (
        <div
          role="group"
          aria-label={copy.viewLabel}
          className="mb-3 flex gap-1 border-b border-border"
          data-testid="purchase-request-views"
        >
          {(
            [
              ["pending", copy.viewPending],
              ["done", copy.viewDone],
              ["all", copy.viewAll],
            ] as const
          ).map(([value, label]) => (
            <button
              key={value}
              type="button"
              aria-pressed={view === value}
              onClick={() => setView(value)}
              data-testid={`purchase-request-view-${value}`}
              className={
                "-mb-px border-b-2 px-3.5 py-2 text-sm font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring " +
                (view === value
                  ? "border-primary text-primary"
                  : "border-transparent text-muted-foreground hover:text-foreground")
              }
            >
              {label}{" "}
              <span className="tabular-nums text-xs font-normal">
                ({requests.filter((request) => inPurchaseView(request.state, value)).length.toLocaleString(formatterLocale(locale))})
              </span>
            </button>
          ))}
        </div>
      ) : null}

      {state === "ready" && requests.length > 0 && shown.length === 0 ? (
        <EmptyState density="compact" title={copy.viewEmpty} testID="purchase-requests-view-empty" />
      ) : null}

      {state === "ready" && requests.length === 0 ? (
        <EmptyState
          density="compact"
          title={appliedQuery === "" ? copy.emptyTitle : copy.emptySearchTitle}
          description={appliedQuery === "" ? copy.emptyBody : copy.emptySearchBody}
          testID="purchase-requests-empty"
        />
      ) : null}

      {state === "ready" && shown.length > 0 ? (
        <TableContainer label={copy.caption}>
          {/* Seven columns do not fit a phone: the table keeps its width and scrolls sideways
              rather than squeezing an email address into one letter per line. */}
          <Table className="min-w-[860px]">
            <TableCaption>{copy.caption}</TableCaption>
            <TableHead>
              <TableRow>
                <TableHeaderCell scope="col">{copy.reference}</TableHeaderCell>
                <TableHeaderCell scope="col">{copy.student}</TableHeaderCell>
                <TableHeaderCell scope="col">{copy.item}</TableHeaderCell>
                <TableHeaderCell scope="col">{copy.price}</TableHeaderCell>
                <TableHeaderCell scope="col">{copy.received}</TableHeaderCell>
                <TableHeaderCell scope="col">{copy.state}</TableHeaderCell>
                <TableHeaderCell scope="col">{copy.actions}</TableHeaderCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {shown.map((request) => (
                <TableRow key={request.id} data-testid={`purchase-request-${request.reference}`}>
                  {/* The reference is the name of this request — a code the Student was given and
                      can quote back. Latin in either language, so `bdi`. */}
                  <TableHeaderCell scope="row">
                    <bdi className="font-mono">{request.reference}</bdi>
                  </TableHeaderCell>
                  <TableCell>
                    <bdi className="block break-all">{request.email}</bdi>
                    {/* The WhatsApp contact rides under the Student, as in the prototype. */}
                    <div className="mt-1 text-xs">
                      <AdminRequestContact
                        snapshot={request.contact_whatsapp_number}
                        profileNumber={request.requester_whatsapp_number}
                      />
                    </div>
                  </TableCell>
                  <TableCell>
                    <bdi className="font-semibold text-foreground">
                      {request.target_kind === "BUNDLE" ? request.bundle_title : (request.course_title || copy.course)}
                    </bdi>
                    {request.target_kind === "SECTION" ? (
                      <p className="mt-1 text-xs text-muted-foreground" data-testid="purchase-request-section">
                        {copy.sectionTag}: <bdi>{request.section_title}</bdi>
                      </p>
                    ) : null}
                    {request.credit_minor_units ? (
                      <p className="mt-1 text-xs text-muted-foreground" data-testid="purchase-request-upgrade">
                        {copy.upgradeTag}:{" "}
                        {copy.upgradeDetail
                          .replace("{gross}", formatFils(request.gross_price_minor_units ?? null, locale))
                          .replace("{credit}", formatFils(request.credit_minor_units, locale))}
                      </p>
                    ) : null}
                    {request.state === "WAITING_PAYMENT" && request.quote_expires_at ? (
                      <p className="mt-1 text-xs text-muted-foreground">
                        {new Date(request.quote_expires_at) <= new Date()
                          ? copy.quoteExpired
                          : `${copy.quoteExpires}: ${formatDate(request.quote_expires_at, locale)}`}
                      </p>
                    ) : null}
                    {request.amount_received_minor_units != null &&
                    request.amount_received_minor_units !== request.price_minor_units ? (
                      <p className="mt-1 text-xs text-muted-foreground">
                        {copy.receivedRecorded}: <bdi>{formatFils(request.amount_received_minor_units, locale)}</bdi>
                      </p>
                    ) : null}
                    {request.target_kind === "BUNDLE" && request.bundle_items ? (
                      <ul className="mt-1 text-xs text-muted-foreground">
                        {request.bundle_items.map((item) => <li key={item.course_id}><bdi>{item.course_title}</bdi></li>)}
                      </ul>
                    ) : null}
                  </TableCell>
                  <TableCell><PriceDisplay price={{ minor_units: request.price_minor_units, regular_minor_units: request.regular_price_minor_units ?? request.price_minor_units, offer_minor_units: request.regular_price_minor_units != null && request.price_minor_units < request.regular_price_minor_units ? request.price_minor_units : null, currency: "KWD" }} locale={locale} compact /></TableCell>
                  <TableCell>
                    {request.amount_received_minor_units != null ? (
                      <bdi className="font-mono tabular-nums">{formatFils(request.amount_received_minor_units, locale)}</bdi>
                    ) : (
                      <span className="text-muted-foreground" aria-label={copy.receivedNone}>
                        —
                      </span>
                    )}
                  </TableCell>
                  <TableCell>
                    <StatusBadge
                      tone={TONE[request.state]}
                      label={copy.status[request.state]}
                      detail={copy.statusDetail[request.state]}
                      labelTestID="purchase-request-state"
                    />
                    <p className="mt-1 text-xs text-muted-foreground">
                      {copy.requested}: {formatDate(request.requested_at, locale)}
                    </p>
                  </TableCell>
                  <TableCell>
                    <div className="flex flex-wrap gap-2">
                      {request.state === "WAITING_PAYMENT" ? (
                        <Button
                          type="button"
                          size="sm"
                          disabled={busy}
                          onClick={() => setPending({ kind: "confirm", request })}
                          aria-label={`${request.target_kind === "BUNDLE" ? copy.bundleConfirm : copy.confirm} — ${request.reference}`}
                        >
                          {request.target_kind === "BUNDLE" ? copy.bundleConfirm : copy.confirm}
                        </Button>
                      ) : null}
                      {request.state === "WAITING_PAYMENT" ||
                      request.state === "INVITATION_CREATED" ? (
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          disabled={busy}
                          onClick={() => setPending({ kind: "cancel", request })}
                          aria-label={`${copy.cancel} — ${request.reference}`}
                        >
                          {copy.cancel}
                        </Button>
                      ) : null}
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      ) : null}

      {pending ? (
        <ConfirmDialog
          open
          onOpenChange={(next) => {
            if (!next && !busy) setPending(null);
          }}
          title={pending.kind === "confirm" ? copy.confirmTitle : copy.cancelTitle}
          body={
            pending.kind === "confirm"
              ? pending.request.target_kind === "BUNDLE"
                ? copy.bundleConfirmBody
                : pending.request.target_kind === "SECTION"
                  ? copy.sectionConfirmBody
                  : copy.confirmBody
              : copy.cancelBody
          }
          confirmDisabled={pending.kind === "confirm" && (receivedInvalid || noteMissing)}
          confirmLabel={pending.kind === "confirm" ? copy.confirmAccept : copy.cancelAccept}
          cancelLabel={copy.keep}
          tone={pending.kind === "confirm" ? "default" : "destructive"}
          busy={busy}
          onConfirm={() => void act()}
          testID="purchase-request-confirm"
        >
          {pending.kind === "confirm" ? (
            <AmountReceivedFields
              quoted={pending.request.price_minor_units}
              received={received}
              note={note}
              invalid={receivedInvalid}
              needsNote={receivedDiffers}
              noteMissing={noteMissing}
              copy={copy}
              locale={locale}
              onReceived={setReceived}
              onNote={setNote}
            />
          ) : null}
        </ConfirmDialog>
      ) : null}
    </WorkspaceSection>
  );
}

function AmountReceivedFields({
  quoted,
  received,
  note,
  invalid,
  needsNote,
  noteMissing,
  copy,
  locale,
  onReceived,
  onNote,
}: {
  quoted: number;
  received: string;
  note: string;
  invalid: boolean;
  needsNote: boolean;
  noteMissing: boolean;
  copy: { receivedLabel: string; receivedHint: string; receivedInvalid: string; noteLabel: string; noteRequired: string };
  locale: "ar" | "en";
  onReceived: (value: string) => void;
  onNote: (value: string) => void;
}) {
  const amountID = React.useId();
  const hintID = React.useId();
  const errorID = React.useId();
  const noteID = React.useId();
  const noteErrorID = React.useId();
  return (
    <div className="mt-4 space-y-3" data-testid="purchase-amount-received">
      <div>
        <label htmlFor={amountID} className="block text-sm font-medium text-foreground">
          {copy.receivedLabel}
        </label>
        <input
          id={amountID}
          dir="ltr"
          inputMode="decimal"
          autoComplete="off"
          className="mt-1 h-10 w-40 rounded-md border border-input bg-background px-3 text-end font-mono text-base"
          value={received}
          placeholder={formatFils(quoted, "en").replace(/[^0-9.]/g, "")}
          aria-invalid={invalid}
          aria-describedby={invalid ? `${hintID} ${errorID}` : hintID}
          onChange={(event) => onReceived(event.target.value)}
        />
        <p id={hintID} className="mt-1 text-xs text-muted-foreground">
          {copy.receivedHint} <bdi>{formatFils(quoted, locale)}</bdi>
        </p>
        {invalid ? (
          <p id={errorID} role="alert" className="mt-1 text-xs font-semibold text-destructive">
            {copy.receivedInvalid}
          </p>
        ) : null}
      </div>
      {needsNote ? (
        <div>
          <label htmlFor={noteID} className="block text-sm font-medium text-foreground">
            {copy.noteLabel}
          </label>
          <textarea
            id={noteID}
            maxLength={500}
            rows={2}
            className="mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
            value={note}
            aria-invalid={noteMissing}
            aria-describedby={noteMissing ? noteErrorID : undefined}
            onChange={(event) => onNote(event.target.value)}
          />
          {noteMissing ? (
            <p id={noteErrorID} className="mt-1 text-xs text-muted-foreground">
              {copy.noteRequired}
            </p>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
