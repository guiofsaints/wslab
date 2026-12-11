"use client";

import { Button } from "@wslab/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@wslab/ui/card";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { CALLBACK_PATH } from "../../auth/session";
import { useSession } from "../../auth/use-session";

// keycloak-js processes the authorization response on this exact redirect
// URI (state, nonce and the PKCE code exchange) and removes the consumed
// parameters. Success continues to the signed-in area by client-side navigation,
// so the in-memory session survives.
export default function LoginCallback() {
  const session = useSession();
  const router = useRouter();

  useEffect(() => {
    if (session.status === "initializing") return;
    // Never leave an unconsumed code, state or error in the address bar.
    if (window.location.hash || window.location.search) {
      window.history.replaceState(null, "", CALLBACK_PATH);
    }
    if (session.status === "authenticated") router.replace("/app");
  }, [session, router]);

  const failed = session.status === "unavailable" || session.status === "anonymous";

  return (
    <main className="grid min-h-screen place-items-center p-6">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle>Signing in</CardTitle>
        </CardHeader>
        <CardContent>
          <div role="status" aria-live="polite" className="flex flex-col gap-3">
            {!failed ? (
              <p data-testid="callback-progress">Completing sign-in…</p>
            ) : (
              <>
                <p data-testid="callback-error">
                  {session.status === "anonymous" && session.notice
                    ? session.notice
                    : session.status === "unavailable"
                      ? session.message
                      : "Sign-in could not be completed. Try again."}
                </p>
                <div>
                  <Button variant="outline" size="sm" onClick={() => router.replace("/")}>
                    Back to the start page
                  </Button>
                </div>
              </>
            )}
          </div>
        </CardContent>
      </Card>
    </main>
  );
}
