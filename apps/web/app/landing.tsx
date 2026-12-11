import { AuthPanel } from "./auth-panel";
import { Mark } from "./mark";
import { StatusPanel } from "./status-panel";

/** The public entry: hero with the sign-in action and the System info footer. */
export function Landing() {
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
        <AuthPanel />
      </main>
      <footer className="mx-auto flex w-full max-w-5xl items-center justify-between gap-4 border-t border-border/60 px-6 py-4 text-xs text-muted-foreground">
        <span>Private laboratory · synthetic data only</span>
        <StatusPanel />
      </footer>
    </div>
  );
}
