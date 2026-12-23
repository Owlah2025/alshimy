import Image from "next/image";
import Link from "next/link";
import { ExternalLink } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { PublicPromo } from "@/lib/api/public-types";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { HeroBand, heroButton, heroText, heroTitle } from "./hero-band";

/**
 * An announcement at the top of the front page (Main and HomeDesktop artboards, `promo`; spec 004, D8). Its
 * picture stands above the title on a phone and beside it from 1024px; without one there is one column. The
 * title says what the picture is.
 */
export function PromoHero({ promo }: { promo: PublicPromo }) {
  const label = promo.button_label || strings.public.promo.details;
  return (
    <HeroBand className={cn("flex flex-col", promo.image_url === null && "lg:grid-cols-1")}>
      <div>
        <h1 className={cn(heroTitle, "mt-0 break-words lg:mt-0")}>{promo.title}</h1>
        {promo.subtitle ? <p className={cn(heroText, "whitespace-pre-line break-words")}>{promo.subtitle}</p> : null}
        <Button asChild variant="gold" className={heroButton}>
          {promo.link.startsWith("/") ? (
            <Link href={promo.link}>{label}</Link>
          ) : (
            <a href={promo.link} target="_blank" rel="noopener">
              {label}
              <ExternalLink className="size-4" strokeWidth={1.75} aria-hidden />
            </a>
          )}
        </Button>
      </div>
      {promo.image_url === null ? null : (
        <div className="relative order-first mb-4 aspect-video overflow-hidden rounded-lg border border-on-navy-border bg-sh-navy-950 lg:order-none lg:mb-0 lg:rounded-[16px]">
          <Image src={promo.image_url} alt="" fill unoptimized priority className="object-cover" />
        </div>
      )}
    </HeroBand>
  );
}
