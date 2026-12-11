import { AuthPanel } from "./auth-panel";
import { StatusPanel } from "./status-panel";

// Rendered per request so the standalone runtime serves (and traces) a real
// request. The page carries no environment data: the client fetches it from
// the Go API through the same origin.
export const dynamic = "force-dynamic";

export default function Page() {
  return (
    <div className="relative isolate flex min-h-screen flex-col overflow-hidden">
      <div
        aria-hidden
        className="pointer-events-none absolute inset-x-0 -top-48 -z-10 mx-auto h-[36rem] max-w-4xl rounded-full bg-[radial-gradient(closest-side,oklch(0.85_0.12_285/0.45),oklch(0.9_0.08_220/0.25),transparent)] blur-3xl"
      />
      <header className="mx-auto flex w-full max-w-5xl items-center justify-between px-6 py-5">
        <span className="flex items-center gap-2 text-sm font-semibold tracking-tight">
          <Mark />
          ws-lab
        </span>
        <span className="text-xs text-muted-foreground">Walking Skeleton Lab</span>
      </header>
      <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col px-6 pt-12 pb-16 sm:pt-20">
        <p className="mb-8 w-fit rounded-md border border-primary px-2 py-1 text-xs font-medium text-primary">
          Branch preview example: this banner exists only on the example branch, so its preview
          environment shows a change that main does not have.
        </p>
        <AuthPanel />
      </main>
      <footer className="mx-auto flex w-full max-w-5xl items-center justify-between gap-4 border-t border-border/60 px-6 py-4 text-xs text-muted-foreground">
        <span>Private laboratory · synthetic data only</span>
        <StatusPanel />
      </footer>
    </div>
  );
}

function Mark() {
  return (
    <span className="grid size-6 place-items-center rounded-md bg-primary text-primary-foreground">
      <svg viewBox="0 0 16 16" className="size-3.5" fill="currentColor" aria-hidden>
        <path d="M8 0c.4 3.9 2.1 5.6 6 6-3.9.4-5.6 2.1-6 6-.4-3.9-2.1-5.6-6-6 3.9-.4 5.6-2.1 6-6Z" />
        <path
          d="M13 10c.2 1.9 1 2.8 3 3-2 .2-2.8 1-3 3-.2-2-1-2.8-3-3 2-.2 2.8-1.1 3-3Z"
          opacity=".6"
        />
      </svg>
    </span>
  );
}
