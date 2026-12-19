import * as React from "react";
import { Slot } from "@radix-ui/react-slot";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

/**
 * Buttons, as the Tokens artboard draws them (`design/prototype/Tokens.dc.html`, «الأزرار»):
 * 46px high, 20px inline padding, 8px corners (`rounded-md`, not a pill), IBM Plex Sans Arabic 600
 * (the ghost button 500). Amiri is never used on a control (§3).
 *
 * - `primary`: navy with white text; in the dark theme `--primary` turns gold with navy text.
 * - `gold`: the one accent action of a view (§9 rule 1) — gold with navy text.
 * - `secondary`: a 1px outline in the primary colour.
 * - `ghost`: text only.
 * - `destructive`: a refusal (رفض) — destructive text on a neutral input-coloured outline.
 */
const buttonVariants = cva(
  "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-md font-body font-semibold transition-colors duration-fast ease-out-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background disabled:pointer-events-none disabled:opacity-50 [&_svg]:size-[18px] [&_svg]:shrink-0",
  {
    variants: {
      variant: {
        primary: "bg-primary text-primary-foreground hover:bg-primary/90",
        gold: "bg-sh-gold-500 text-sh-navy-900 hover:bg-sh-gold-500/90",
        secondary:
          "border border-button-outline bg-transparent text-button-outline-foreground hover:bg-accent",
        ghost: "font-medium text-primary hover:bg-accent",
        destructive: "border border-input bg-transparent text-destructive hover:bg-destructive/5",
      },
      size: {
        default: "h-[46px] px-5 text-base",
        // The tall action of a form (the prototype's 50px submit buttons, Ask and Admin artboards).
        lg: "h-[50px] px-6 text-base",
        // Still a 44px touch target (constitution IV).
        sm: "h-11 px-4 text-[15px]",
        // A square icon button: the 44px header buttons of the Main artboard.
        icon: "size-11 [&_svg]:size-[22px]",
      },
    },
    defaultVariants: {
      variant: "primary",
      size: "default",
    },
  },
);

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean;
}

const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, asChild = false, ...props }, ref) => {
    const Comp = asChild ? Slot : "button";
    return <Comp className={cn(buttonVariants({ variant, size, className }))} ref={ref} {...props} />;
  },
);
Button.displayName = "Button";

export { Button, buttonVariants };
