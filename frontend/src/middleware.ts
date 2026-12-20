import { NextResponse, type NextRequest } from "next/server";

/**
 * Hands the admin layout the path it is rendering, so the admin gate can send a signed-out visitor
 * to sign in and back to the exact page (`src/lib/identity/require-admin.ts`). A layout is not told
 * its path otherwise. The header is set on the request only, and any copy a client sent is replaced.
 */
export function middleware(request: NextRequest) {
  const forwarded = new Headers(request.headers);
  forwarded.set("x-alshimy-pathname", `${request.nextUrl.pathname}${request.nextUrl.search}`);
  return NextResponse.next({ request: { headers: forwarded } });
}

export const config = { matcher: ["/admin", "/admin/:path*"] };
