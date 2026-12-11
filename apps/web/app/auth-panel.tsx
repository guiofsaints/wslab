"use client";

import { Badge } from "@wslab/ui/badge";
import { Button } from "@wslab/ui/button";
import { usePathname, useRouter } from "next/navigation";
import { useEffect } from "react";
import { login } from "./auth/session";
import { useSession } from "./auth/use-session";

export function AuthPanel() {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  // The signed-in area lives at /app; the home is only the entry.
  useEffect(() => {
    if (session.status === "authenticated" && pathname !== "/app") router.replace("/app");
  }, [session.status, pathname, router]);
  return (
    <section
      className="flex flex-col items-center gap-6 text-center"
      aria-busy={session.status === "initializing"}
    >
      <Badge className="bg-background/70 backdrop-blur">AI-native walking skeleton</Badge>
      <h1 className="text-4xl font-semibold tracking-tight text-balance sm:text-6xl">
        Agents draft.
        <br />
        <span className="text-muted-foreground">You decide.</span>
      </h1>
      <p className="max-w-md text-base text-balance text-muted-foreground">
        Sign in, pick a contact and let an agent propose a follow-up. Nothing happens until you
        approve it.
      </p>
      <div role="status" aria-live="polite" className="flex flex-col items-center gap-3">
        {session.status === "authenticated" && (
          <p className="text-sm text-muted-foreground">Opening your workspace…</p>
        )}
        {session.status === "initializing" && (
          <p className="text-sm text-muted-foreground" data-testid="auth-loading">
            Loading identity configuration…
          </p>
        )}
        {session.status === "unavailable" && (
          <p className="text-sm text-danger" data-testid="auth-unavailable">
            {session.message}
          </p>
        )}
        {session.status === "anonymous" && (
          <>
            <Button size="lg" onClick={() => void login()} data-testid="login">
              Sign in
            </Button>
            <p className="text-xs text-muted-foreground" data-testid="auth-anonymous">
              {session.notice ? `${session.notice} ` : ""}Not signed in ({session.config.realm}).
            </p>
          </>
        )}
      </div>
    </section>
  );
}
