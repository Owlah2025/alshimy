"use client";

import * as React from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { strings } from "@/lib/strings";

export type Filter = { name: string; label: string; options: { value: string; label: string }[] };

/**
 * The filters over an admin list. They live in the address, so a filtered list can be reloaded and
 * shared, and the server answers with the filtered rows.
 */
export function FilterBar({ label, search, filters }: { label: string; search?: string; filters: Filter[] }) {
  const router = useRouter();
  const pathname = usePathname() ?? "";
  const params = useSearchParams();
  const [pending, startTransition] = React.useTransition();

  const apply = (name: string, value: string) => {
    const next = new URLSearchParams(params?.toString());
    if (value) next.set(name, value);
    else next.delete(name);
    next.delete("page");
    startTransition(() => router.replace(next.size > 0 ? `${pathname}?${next}` : pathname, { scroll: false }));
  };

  return (
    <form
      role="search"
      aria-label={label}
      aria-busy={pending}
      className="mt-4 flex flex-wrap items-end gap-2.5"
      onSubmit={(event) => {
        event.preventDefault();
        apply("q", String(new FormData(event.currentTarget).get("q") ?? "").trim());
      }}
    >
      {search ? (
        <div className="flex min-w-0 flex-[1_1_240px] items-end gap-2">
          <Input name="q" type="search" controlSize="sm" aria-label={search} placeholder={search} defaultValue={params?.get("q") ?? ""} />
          <Button type="submit" variant="secondary" size="icon" aria-label={strings.content.list.searchButton} className="shrink-0 border-input bg-card">
            <Search aria-hidden />
          </Button>
        </div>
      ) : null}
      {filters.map((filter) => (
        <label key={filter.name} className="flex min-w-0 flex-[0_1_180px] flex-col gap-1 text-[13px] font-semibold text-nav-muted">
          {filter.label}
          <Select controlSize="sm" value={params?.get(filter.name) ?? ""} onChange={(event) => apply(filter.name, event.target.value)}>
            <option value="">{strings.content.all}</option>
            {filter.options.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </Select>
        </label>
      ))}
    </form>
  );
}

/** The publish states as filter options. */
export const stateFilter: Filter = {
  name: "state",
  label: strings.content.list.state,
  options: (["published", "draft", "hidden"] as const).map((state) => ({ value: state, label: strings.content.states[state] })),
};
