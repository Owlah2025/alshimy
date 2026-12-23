import { Container } from "@/components/layout/container";
import { cn } from "@/lib/utils";

/** The title, the line under it and the button, as the artboards draw them on the band. */
export const heroTitle = "mt-3.5 text-h1 text-white lg:mt-[18px] lg:text-[52px] lg:leading-[1.3]";
export const heroText = "mt-1.5 text-[15px] leading-[1.7] text-on-navy-muted lg:mt-2.5 lg:max-w-[520px] lg:text-lg lg:leading-[1.8]";
export const heroButton = "mt-[18px] text-[15px] focus-visible:ring-sh-gold-300 lg:mt-6 lg:h-[50px] lg:px-6 lg:text-base";

/** The navy band that opens the front page: one column, and from 1024px two (Main and HomeDesktop artboards). */
export function HeroBand({ className, children }: { className?: string; children: React.ReactNode }) {
  return (
    <section className="bg-pattern text-sh-ivory" data-testid="hero">
      <Container className={cn("px-4 pb-6 pt-5 lg:grid lg:grid-cols-2 lg:items-center lg:gap-10 lg:py-12", className)}>{children}</Container>
    </section>
  );
}
