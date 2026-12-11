import { Landing } from "./landing";

// Rendered per request so the standalone runtime serves (and traces) a real
// request. The page carries no environment data: the client fetches it from
// the Go API through the same origin.
export const dynamic = "force-dynamic";

export default function Page() {
  return <Landing />;
}
