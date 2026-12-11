"use client";

// The signed-in area (/app): a shell with the session and tenant in the
// sidebar, and the contact read and follow-up flow as the main content.

import type { ContactView, Me } from "@wslab/api-client";
import { Badge } from "@wslab/ui/badge";
import { Button } from "@wslab/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@wslab/ui/card";
import { Input, NativeSelect } from "@wslab/ui/input";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  SessionEndedError,
  currentEpoch,
  logout,
  protectedApi,
  rejectedByApi,
} from "./auth/session";
import { FollowupPanel } from "./followup-panel";
import { Mark } from "./mark";
import { StatusPanel } from "./status-panel";

// Synthetic fixture identifiers (database/seeds/p02-fixtures.json), offered
// as shortcuts only; any identifier can be typed. Go decides visibility.
const DEFAULT_CONTACT = "c0a00001-0000-4000-8000-000000000001";
const FIXTURE_CONTACTS = [
  { id: "c0a00001-0000-4000-8000-000000000001", label: "Tenant A, assigned to the viewer" },
  { id: "c0a00002-0000-4000-8000-000000000002", label: "Tenant A, not assigned to the viewer" },
  { id: "c0b00001-0000-4000-8000-000000000001", label: "Tenant B" },
];

type Result =
  | { kind: "none" }
  | { kind: "loading" }
  | { kind: "contact"; contact: ContactView }
  | { kind: "error"; message: string };

const ERROR_MESSAGES: Record<string, string> = {
  contact_not_found: "Contact not found or not available to you.",
  action_forbidden: "Your membership does not allow reading contacts.",
  tenant_selection_required: "Select a tenant first.",
  invalid_request: "Enter a valid contact identifier.",
  identity_unavailable: "Identity service is unavailable. Try again shortly.",
};

function problemMessage(code: unknown) {
  return (
    (typeof code === "string" && ERROR_MESSAGES[code]) || "The request could not be completed."
  );
}

export function Workspace({ subject, realm }: { subject: string; realm: string }) {
  const [me, setMe] = useState<Me | null>(null);
  const [meError, setMeError] = useState<string | null>(null);
  const [tenant, setTenant] = useState<string>("");
  const [contactId, setContactId] = useState(DEFAULT_CONTACT);
  const [result, setResult] = useState<Result>({ kind: "none" });
  // Contact reads have their own sequence: a newer read, a tenant change, an
  // edit or unmounting invalidates an older response. Profile loading is not
  // affected by any of them; only the end of the session (which unmounts
  // this component, keyed by subject) or a new epoch discards it.
  const contactSeq = useRef(0);

  useEffect(() => {
    const epoch = currentEpoch();
    let active = true;
    protectedApi
      .GET("/api/v1/me", { cache: "no-store" })
      .then(({ data, response }) => {
        if (!active || epoch !== currentEpoch()) return;
        if (response.status === 401) return rejectedByApi(epoch);
        if (!data) return setMeError("Your profile could not be loaded.");
        setMe(data);
        setTenant(data.selectedTenantId ?? "");
      })
      .catch((e: unknown) => {
        if (!active || epoch !== currentEpoch() || e instanceof SessionEndedError) return;
        setMeError("Your profile could not be loaded.");
      });
    return () => {
      active = false;
      contactSeq.current += 1; // unmounting drops any contact response too
    };
  }, []);

  const selectTenant = useCallback((t: string) => {
    contactSeq.current += 1; // a late contact response for the old tenant is dropped
    setTenant(t);
    setResult({ kind: "none" });
  }, []);

  // Reads wait for the profile (memberships decide the tenant selector); a
  // failed profile load does not block them, the Go API still decides.
  const profilePending = me === null && meError === null;

  const read = useCallback(async () => {
    if (profilePending) return;
    const seq = ++contactSeq.current;
    const epoch = currentEpoch();
    const current = () => seq === contactSeq.current && epoch === currentEpoch();
    setResult({ kind: "loading" });
    try {
      const { data, error, response } = await protectedApi.GET("/api/v1/contacts/{contactId}", {
        params: {
          path: { contactId: contactId.trim() },
          header: tenant ? { "X-Wslab-Tenant": tenant } : {},
        },
        cache: "no-store",
      });
      if (!current()) return;
      if (response.status === 401) {
        rejectedByApi(epoch);
        return;
      }
      if (data) setResult({ kind: "contact", contact: data });
      else
        setResult({
          kind: "error",
          message: problemMessage(error && "code" in error ? error.code : undefined),
        });
    } catch (e) {
      if (!current() || e instanceof SessionEndedError) return;
      setResult({ kind: "error", message: "The request could not be completed." });
    }
  }, [contactId, tenant, profilePending]);

  const selected = me?.memberships.find((m) => m.tenantId === tenant);

  return (
    <div className="flex min-h-screen flex-col bg-muted/40 lg:flex-row">
      <aside className="flex shrink-0 flex-col gap-6 border-b border-border bg-background p-4 lg:sticky lg:top-0 lg:h-screen lg:w-72 lg:border-r lg:border-b-0">
        <div className="flex items-center justify-between">
          <span className="flex items-center gap-2 text-sm font-semibold tracking-tight">
            <Mark />
            ws-lab
          </span>
          <Button variant="outline" size="sm" onClick={() => void logout()} data-testid="logout">
            Sign out
          </Button>
        </div>
        <nav aria-label="Workspace" className="flex flex-col gap-1 text-sm">
          <a
            href="#contact"
            className="rounded-md bg-accent px-3 py-2 font-medium text-accent-foreground"
            aria-current="page"
          >
            Workspace
          </a>
        </nav>
        <section aria-label="Session" className="flex flex-col gap-3 text-sm lg:mt-auto">
          <dl className="grid grid-cols-1 gap-1 [&>dd]:mb-2 [&>dt]:text-xs">
            <dt className="text-muted-foreground">Tenant</dt>
            <dd className="min-w-0" data-testid="tenant">
              {me && me.memberships.length > 1 ? (
                <NativeSelect
                  aria-label="Tenant"
                  className="w-full"
                  value={tenant}
                  onChange={(e) => selectTenant(e.target.value)}
                >
                  <option value="">Select a tenant</option>
                  {me.memberships.map((m) => (
                    <option key={m.tenantId} value={m.tenantId}>
                      {m.tenantId}
                    </option>
                  ))}
                </NativeSelect>
              ) : (
                <span className="font-mono text-xs break-all">
                  {me ? tenant || "No membership" : "…"}
                </span>
              )}
            </dd>
            <dt className="text-muted-foreground">Realm</dt>
            <dd className="font-mono text-xs" data-testid="realm">
              {realm}
            </dd>
            <dt className="text-muted-foreground">Subject</dt>
            <dd className="font-mono text-xs break-all" data-testid="subject">
              {subject}
            </dd>
          </dl>
          <div className="flex flex-wrap gap-1.5" data-testid="actions">
            {selected?.actions.map((a) => (
              <Badge key={a} tone="success">
                {a}
              </Badge>
            )) ?? <span className="text-muted-foreground">No actions</span>}
          </div>
          {meError && (
            <p className="text-danger" data-testid="me-error">
              {meError}
            </p>
          )}
          <div className="border-t border-border pt-3 text-xs text-muted-foreground">
            <StatusPanel />
          </div>
        </section>
      </aside>
      <main className="mx-auto flex w-full max-w-4xl flex-1 flex-col gap-6 p-4 sm:p-8">
        <header className="flex flex-col gap-1">
          <h1 className="text-2xl font-semibold tracking-tight">Workspace</h1>
          <p className="text-sm text-muted-foreground">
            Read a contact, let an agent draft a follow-up, then decide.
          </p>
        </header>
        <Card id="contact">
          <CardHeader>
            <CardTitle>Contact</CardTitle>
            <CardDescription>
              Visibility and sensitive fields are decided by the API for the selected tenant.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form
              className="flex flex-col gap-3"
              onSubmit={(e) => {
                e.preventDefault();
                void read();
              }}
            >
              <label className="flex flex-col gap-1 text-sm font-medium">
                Contact identifier
                <div className="flex gap-2">
                  <Input
                    className="font-mono"
                    list="fixture-contacts"
                    value={contactId}
                    onChange={(e) => {
                      contactSeq.current += 1;
                      setContactId(e.target.value);
                      setResult({ kind: "none" });
                    }}
                    data-testid="contact-id"
                  />
                  <Button
                    type="submit"
                    disabled={profilePending || result.kind === "loading"}
                    data-testid="read-contact"
                  >
                    Read contact
                  </Button>
                </div>
                <datalist id="fixture-contacts">
                  {FIXTURE_CONTACTS.map((c) => (
                    <option key={c.id} value={c.id} label={c.label} />
                  ))}
                </datalist>
              </label>
              {profilePending && (
                <span className="text-sm text-muted-foreground" data-testid="profile-pending">
                  Loading your memberships…
                </span>
              )}
              <div aria-live="polite" data-testid="contact-result">
                {result.kind === "loading" && (
                  <p className="text-sm text-muted-foreground">Loading…</p>
                )}
                {result.kind === "error" && (
                  <p className="text-sm text-danger" data-testid="contact-error">
                    {result.message}
                  </p>
                )}
                {result.kind === "contact" && (
                  <dl className="grid grid-cols-1 gap-x-6 gap-y-2 rounded-xl border border-border bg-muted/40 p-4 text-sm sm:grid-cols-[max-content_1fr]">
                    <dt className="text-muted-foreground">Name</dt>
                    <dd data-testid="contact-name">{result.contact.displayName}</dd>
                    {result.contact.email !== undefined && (
                      <>
                        <dt className="text-muted-foreground">Email</dt>
                        <dd data-testid="contact-email">{result.contact.email}</dd>
                      </>
                    )}
                  </dl>
                )}
              </div>
            </form>
          </CardContent>
        </Card>
        {/* Keyed by tenant: a tenant change drops every pending or private response. */}
        {me && (
          <Card>
            <CardContent className="pt-6">
              <FollowupPanel key={tenant} tenant={tenant} contactId={contactId} />
            </CardContent>
          </Card>
        )}
      </main>
    </div>
  );
}
