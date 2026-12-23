import { Container } from "@/components/layout/container";
import { cn } from "@/lib/utils";

/** The navy band that opens the front page: one column, and from 1024px two (Main and HomeDesktop artboards). */
export function HeroBand({ className, children }: { className?: string; children: React.ReactNode }) {
  return (
    <section className="bg-pattern text-sh-ivory" data-testid="hero">
      <Container className={cn("px-4 pb-6 pt-5 lg:grid lg:grid-cols-2 lg:items-center lg:gap-10 lg:py-12", className)}>{children}</Container>
    </section>
  );
}
