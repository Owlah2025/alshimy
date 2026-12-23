import Link from "next/link";
import { ChevronRight } from "lucide-react";
import { Container } from "@/components/layout/container";

/**
 * The navy band with the site's pattern that opens a series and «عن الشيخ» (SeriesDetail and About
 * artboards): back, an optional action on the other side, and the page's title and facts. From 1024px
 * it is under the desktop header, in the 1200px container (D3).
 */
export function PatternBand({
  back,
  action,
  children,
}: {
  back: { href: string; label: string };
  action?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <header className="bg-pattern text-sh-ivory" data-testid="pattern-band">
      <Container className="px-4 pb-[22px] pt-2 lg:pb-12 lg:pt-6">
        <div className="-mx-2 flex justify-between">
          <Link
            href={back.href}
            aria-label={back.label}
            className="flex size-11 items-center justify-center rounded-md text-sh-ivory focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300"
          >
            <ChevronRight className="size-[22px]" strokeWidth={1.75} aria-hidden />
          </Link>
          {action}
        </div>
        {children}
      </Container>
    </header>
  );
}
