"use client";

import { useSession } from "../auth/use-session";
import { Landing } from "../landing";
import { Workspace } from "../workspace";

// The signed-in area. The session lives only in memory, so a fresh load of
// this route, a sign-out or an ended session shows the public entry in place
// (with any session notice and the sign-in action) instead of navigating
// away while a logout request may still be leaving the page.
export default function AppPage() {
  const session = useSession();
  if (session.status !== "authenticated") return <Landing />;
  // Keyed by subject: any identity change remounts and drops every private value.
  return <Workspace key={session.subject} subject={session.subject} realm={session.config.realm} />;
}
