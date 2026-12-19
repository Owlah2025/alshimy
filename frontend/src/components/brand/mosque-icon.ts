import * as React from "react";

/**
 * The small mosque the prototype draws for «عن الشيخ» (Menu and Tokens artboards). lucide-react
 * 0.417 has no mosque, so this is the prototype's own path, drawn like a Lucide icon: a 24×24
 * outline in `currentColor` at stroke 1.75, decorative unless given a label.
 *
 * Written without JSX so the navigation lists, which the node:test build compiles, can import it.
 */
export const mosquePath = "M2 21h20M4 21V9M3 9h2M4 9V6M8 21v-6a4 4 0 0 1 8 0v6M12 11V8M20 21V9M19 9h2M20 9V6";

export type MosqueIconProps = React.SVGProps<SVGSVGElement> & { strokeWidth?: number | string };

export function MosqueIcon({ strokeWidth = 1.75, ...props }: MosqueIconProps) {
  return React.createElement(
    "svg",
    {
      xmlns: "http://www.w3.org/2000/svg",
      width: 24,
      height: 24,
      viewBox: "0 0 24 24",
      fill: "none",
      stroke: "currentColor",
      strokeWidth,
      strokeLinecap: "round",
      strokeLinejoin: "round",
      "aria-hidden": true,
      focusable: false,
      ...props,
    },
    React.createElement("path", { d: mosquePath }),
  );
}
