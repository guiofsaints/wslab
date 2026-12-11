import { AuthPanel } from "./auth-panel";
import { StatusPanel } from "./status-panel";

// Rendered per request so the standalone runtime serves (and traces) a real
// request. The page carries no environment data: the client fetches it from
// the Go API through the same origin.
export const dynamic = "force-dynamic";

export default function Page() {
  return (
    <main className="mx-auto flex max-w-3xl flex-col gap-6 p-6 sm:p-10">
      <header className="flex flex-col gap-1">
        <p className="text-sm font-medium text-primary">ws-lab · Walking Skeleton Lab</p>
        <h1 className="text-2xl font-semibold">Runtime status</h1>
        <p className="w-fit rounded-md border border-primary px-2 py-1 text-xs font-medium text-primary">
          Branch preview example: this banner exists only on the example branch, so its preview
          environment shows a change that main does not have.
        </p>
        <p className="text-sm">
          Private laboratory environment with synthetic data only. Values below come from the Go API
          at request time.
        </p>
      </header>
      <StatusPanel />
      <AuthPanel />
    </main>
  );
}
