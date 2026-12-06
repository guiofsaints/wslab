// Positive and negative fixtures for the RDV2 convention gate. Every
// noncompliant history is created in an isolated temporary repository; the
// real checkout is never given an invalid commit or a disabled hook.
import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync, mkdirSync, copyFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const SCRIPT = join(ROOT, "ops/conventions/conventions.mjs");
const REAL = JSON.parse(readFileSync(join(ROOT, "config/repository-conventions.json"), "utf8"));
const REFS = "\n\nRefs: RDV2-WS-P02\n";
const CHANGELOG = "# Changelog\n\n## [Unreleased]\n\n### Added\n\n- Foundation.\n";

const temps = [];
process.on("exit", () => temps.forEach((d) => rmSync(d, { recursive: true, force: true })));
const tmp = () => {
  const d = mkdtempSync(join(tmpdir(), "rdv2-conv-"));
  temps.push(d);
  return d;
};

function git(dir, ...args) {
  const r = spawnSync(
    "git",
    [
      "-C",
      dir,
      "-c",
      "user.name=Fixture",
      "-c",
      "user.email=fixture@example.test",
      "-c",
      "commit.gpgsign=false",
      ...args,
    ],
    {
      encoding: "utf8",
    },
  );
  assert.equal(r.status, 0, `git ${args.join(" ")}: ${r.stderr}`);
  return r.stdout.trim();
}

function commit(dir, message, files = {}) {
  for (const [p, c] of Object.entries(files)) {
    mkdirSync(dirname(join(dir, p)), { recursive: true });
    writeFileSync(join(dir, p), c);
  }
  git(dir, "add", "-A");
  // --no-verify here is the fixture's own isolated repository with no hooks;
  // it also simulates a contributor who bypassed the local feedback hook.
  git(dir, "commit", "--no-verify", "--allow-empty", "-q", "-m", message);
  return git(dir, "rev-parse", "HEAD");
}

// A repository whose first commit (pre-adoption, deliberately nonconforming) is the baseline.
function fixtureRepo({ exceptions = [] } = {}) {
  const dir = tmp();
  git(dir, "init", "-q", "-b", "p01/legacy");
  const baseline = commit(dir, "Legacy P01 subject without convention", {
    "CHANGELOG.md": CHANGELOG,
    "README.md": "x\n",
  });
  const cfg = structuredClone(REAL);
  cfg.adoption.baseline = baseline;
  cfg.historicalExceptions = exceptions.map((e) => ({
    ...e,
    sha: e.sha ?? baseline,
    reason: "fixture",
  }));
  const config = join(tmp(), "conventions.json");
  writeFileSync(config, JSON.stringify(cfg));
  return { dir, baseline, config, cfg };
}

function run(args, { repo, config, env = {} } = {}) {
  const extra = [...(repo ? ["--repo", repo] : []), ...(config ? ["--config", config] : [])];
  const cleanEnv = { ...process.env };
  delete cleanEnv.BRANCH_NAME;
  delete cleanEnv.HEAD_REF;
  delete cleanEnv.BASE_REF;
  const r = spawnSync(process.execPath, [SCRIPT, ...args, ...extra], {
    encoding: "utf8",
    env: { ...cleanEnv, ...env },
  });
  return { code: r.status, out: r.stdout + r.stderr };
}
const ok = (r) => assert.equal(r.code, 0, r.out);
const rejects = (r, re) => {
  assert.notEqual(r.code, 0, `expected failure, got: ${r.out}`);
  if (re) assert.match(r.out, re);
};

// --- branches ---------------------------------------------------------------
test("valid branch names pass", () => {
  for (const b of [
    "main",
    "feat/rdv2-ws-p02-identity-authorization",
    "ci/rdv2-ws-p01-check-4ade523",
    "chore/rdv2-ws-p08-release-v0-1-0",
    "fix/rdv2-ws-p03-a-mcp-auth",
  ]) {
    ok(run(["branch", b]));
  }
});

test("invalid branch names fail", () => {
  for (const b of [
    "p02/identity",
    "verification/p01-check-4ade523",
    "develop",
    "staging",
    "gui",
    "feat/identity",
    "feat/RDV2-WS-P02-identity",
    "feat/rdv2-ws-p2-identity",
    "feature/rdv2-ws-p02-identity",
    "feat/rdv2-ws-p02-A-identity",
    "feat/rdv2-ws-p02-identity_auth",
    "feat/rdv2-ws-p02-identity-",
    "feat/rdv2-ws-p02-" + "x".repeat(90),
    "HEAD",
    "refs/pull/12/merge",
    "",
  ]) {
    rejects(run(["branch", b]));
  }
});

// --- messages ---------------------------------------------------------------
function lint(message, branch) {
  const f = join(tmp(), "MSG");
  writeFileSync(f, message);
  return run(["message", f, ...(branch ? ["--branch", branch] : [])]);
}

test("compliant messages pass", () => {
  ok(lint("chore(repo): enforce contribution and release conventions\n\nWhy it matters." + REFS));
  ok(
    lint(
      "feat(api)!: require tenant selection\n\nBREAKING CHANGE: clients with several memberships send X-Rdv2-Tenant.\nRefs: RDV2-WS-P02\n",
    ),
  );
  ok(lint("revert(api): undo the contact read\n\nThis reverts commit 0123456." + REFS));
});

test("invalid type, scope, trailer and header fail", () => {
  rejects(lint("feature(api): add x" + REFS), /type-enum/);
  rejects(lint("feat: add x" + REFS), /scope-empty/);
  rejects(lint("feat(crm): add x" + REFS), /scope-enum/);
  rejects(lint("feat(api): add x\n"), /rdv2-refs-trailer/);
  rejects(lint("feat(api): add x\n\nRefs: #12\n"), /rdv2-refs-trailer/);
  rejects(lint("feat(api): add x\n\nRefs: rdv2-ws-p02\n"), /rdv2-refs-trailer/);
  rejects(lint("feat(api): Add x" + REFS), /subject-case/);
  rejects(lint("feat(api): add x." + REFS), /subject-full-stop/);
  rejects(lint("feat(api): " + "a".repeat(100) + REFS), /header-max-length/);
});

test("malformed breaking markers fail", () => {
  rejects(lint("feat(api)!: drop field" + REFS), /rdv2-breaking-change/);
  rejects(
    lint("feat(api): drop field\n\nBREAKING CHANGE: field removed.\nRefs: RDV2-WS-P02\n"),
    /rdv2-breaking-change/,
  );
});

test("merge, revert, version-only and fixup messages are not ignored", () => {
  for (const m of [
    "Merge branch 'feat/x' into main",
    'Revert "feat(api): add x"',
    "v0.1.0",
    "0.1.0",
    "fixup! feat(api): add x",
    "squash! feat(api): add x",
    "WIP",
  ]) {
    rejects(lint(m + "\n"));
  }
});

test("message mode also validates the intended branch", () => {
  rejects(lint("chore(repo): enforce conventions" + REFS, "p02/identity"));
  ok(lint("chore(repo): enforce conventions" + REFS, "feat/rdv2-ws-p02-identity-authorization"));
});

// --- ranges -----------------------------------------------------------------
const VALID_BRANCH = "feat/rdv2-ws-p02-identity-authorization";
const clEntry = (text) => CHANGELOG.replace("- Foundation.\n", `- Foundation.\n- ${text}\n`);

test("every introduced commit is validated; one invalid commit between valid ones fails", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", VALID_BRANCH);
  commit(f.dir, "docs(docs): describe x" + REFS, { "a.md": "a\n" });
  const r1 = run(["check"], { repo: f.dir, config: f.config });
  ok(r1);
  const bad = commit(f.dir, "update stuff", { "b.md": "b\n" });
  commit(f.dir, "docs(docs): describe y" + REFS, { "c.md": "c\n" });
  rejects(run(["check"], { repo: f.dir, config: f.config }), new RegExp(`commit ${bad}`));
});

test("hook bypass (--no-verify) is still rejected by the authoritative checker", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", VALID_BRANCH);
  commit(f.dir, "quick fix without convention", { "a.md": "a\n" }); // committed with --no-verify
  rejects(run(["check"], { repo: f.dir, config: f.config }), /violates the commit policy/);
});

test("merge commits fail even with a compliant message", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", VALID_BRANCH);
  commit(f.dir, "docs(docs): one" + REFS, { "a.md": "a\n" });
  git(f.dir, "switch", "-q", "-c", "docs/rdv2-ws-p02-side", f.baseline);
  commit(f.dir, "docs(docs): two" + REFS, { "b.md": "b\n" });
  git(f.dir, "switch", "-q", VALID_BRANCH);
  git(
    f.dir,
    "merge",
    "--no-ff",
    "-q",
    "-m",
    "docs(docs): merge side" + REFS,
    "docs/rdv2-ws-p02-side",
  );
  rejects(run(["check"], { repo: f.dir, config: f.config }), /merge commit/);
});

test("detached CI head uses the given source branch, never HEAD", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", VALID_BRANCH);
  const head = commit(f.dir, "docs(docs): one" + REFS, { "a.md": "a\n" });
  git(f.dir, "switch", "-q", "--detach", head);
  rejects(run(["check"], { repo: f.dir, config: f.config }), /detached HEAD/);
  ok(
    run(["check"], {
      repo: f.dir,
      config: f.config,
      env: { HEAD_REF: head, BRANCH_NAME: VALID_BRANCH },
    }),
  );
  rejects(
    run(["check"], {
      repo: f.dir,
      config: f.config,
      env: { HEAD_REF: head, BRANCH_NAME: "p02/identity" },
    }),
  );
  rejects(
    run(["check"], {
      repo: f.dir,
      config: f.config,
      env: { HEAD_REF: head, BRANCH_NAME: "refs/pull/7/merge" },
    }),
  );
  rejects(
    run(["check"], { repo: f.dir, config: f.config, env: { HEAD_REF: head, BRANCH_NAME: "HEAD" } }),
  );
  rejects(
    run(["check"], { repo: f.dir, config: f.config, env: { HEAD_REF: head } }),
    /BRANCH_NAME is required/,
  );
});

test("empty, truncated, unrelated and narrowed ranges fail", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", VALID_BRANCH);
  rejects(run(["check"], { repo: f.dir, config: f.config }), /empty range/);
  const bad = commit(f.dir, "bad subject", { "a.md": "a\n" });
  const head = commit(f.dir, "docs(docs): good" + REFS, { "b.md": "b\n" });
  // Narrowing attempts: BASE_REF at HEAD or at the bad commit cannot hide it.
  rejects(run(["check"], { repo: f.dir, config: f.config, env: { BASE_REF: head } }));
  rejects(run(["check"], { repo: f.dir, config: f.config, env: { BASE_REF: bad } }));
  // Unrelated base / unrelated history.
  const other = tmp();
  git(other, "init", "-q", "-b", VALID_BRANCH);
  commit(other, "docs(docs): unrelated root" + REFS, {
    "CHANGELOG.md": CHANGELOG,
    "other.md": "unrelated\n",
  });
  rejects(
    run(["check"], { repo: other, config: f.config, env: { BRANCH_NAME: VALID_BRANCH } }),
    /missing|baseline/,
  );
  // Shallow clone without the baseline: missing history.
  const shallow = tmp();
  spawnSync("git", [
    "clone",
    "-q",
    "--depth",
    "1",
    "--branch",
    VALID_BRANCH,
    `file://${f.dir}`,
    shallow,
  ]);
  rejects(
    run(["check"], { repo: shallow, config: f.config, env: { BRANCH_NAME: VALID_BRANCH } }),
    /missing|truncated/,
  );
});

test("frozen historical exception passes only at its exact SHA", () => {
  const f = fixtureRepo({ exceptions: [{ ref: "refs/heads/p01/legacy" }] });
  ok(run(["check"], { repo: f.dir, config: f.config }));
  commit(f.dir, "docs(docs): new work on a frozen ref" + REFS, { "a.md": "a\n" });
  rejects(run(["check"], { repo: f.dir, config: f.config }), /frozen pre-adoption ref/);
});

// --- changelog --------------------------------------------------------------
test("a release-visible change without a CHANGELOG entry fails; whitespace does not count", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", VALID_BRANCH);
  commit(f.dir, "feat(api): add contact read" + REFS, { "x.go": "package x\n" });
  rejects(run(["check"], { repo: f.dir, config: f.config }), /CHANGELOG/);
  commit(f.dir, "docs(docs): reflow changelog" + REFS, {
    "CHANGELOG.md": CHANGELOG.replace("\n\n### Added", "\n\n\n### Added"),
  });
  rejects(run(["check"], { repo: f.dir, config: f.config }), /CHANGELOG/);
  commit(f.dir, "docs(docs): record contact read" + REFS, {
    "CHANGELOG.md": clEntry("Contact read."),
  });
  ok(run(["check"], { repo: f.dir, config: f.config }));
});

test("contract path changes require an entry; docs-only changes do not", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", VALID_BRANCH);
  commit(f.dir, "docs(docs): explain x" + REFS, { "docs/x.md": "x\n" });
  ok(run(["check"], { repo: f.dir, config: f.config }));
  commit(f.dir, "refactor(contracts): reorder schema" + REFS, {
    "contracts/http/openapi.yaml": "openapi: 3.0.3\n",
  });
  rejects(run(["check"], { repo: f.dir, config: f.config }), /changes contracts\//);
});

test("an invented released section without its tag fails", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", VALID_BRANCH);
  commit(f.dir, "docs(docs): add release" + REFS, {
    "CHANGELOG.md": CHANGELOG + "\n## [0.1.0] - 2026-12-06\n\n### Added\n\n- X.\n",
  });
  rejects(run(["check"], { repo: f.dir, config: f.config }), /without the tag v0\.1\.0/);
});

// --- release ----------------------------------------------------------------
test("release version policy", () => {
  const f = fixtureRepo();
  for (const v of [
    "0.1.0",
    "v0.1",
    "v0.1.0-rc.0",
    "v0.1.0-beta.1",
    "v01.0.0",
    "v0.1.0+build.1",
    "v0.1.0-rc.01",
  ]) {
    rejects(run(["release", v], { repo: f.dir, config: f.config }), /must be vX\.Y\.Z/);
  }
  ok(run(["release", "v0.1.0-rc.1"], { repo: f.dir, config: f.config }));
  rejects(run(["release", "v0.1.0"], { repo: f.dir, config: f.config }), /no "## \[0\.1\.0\]/);
  git(f.dir, "tag", "-a", "v0.1.0-rc.1", "-m", "fixture");
  rejects(run(["release", "v0.1.0-rc.1"], { repo: f.dir, config: f.config }), /already exists/);
  git(f.dir, "tag", "-a", "v0.2.0", "-m", "fixture");
  rejects(run(["release", "v0.1.1"], { repo: f.dir, config: f.config }), /does not advance/);
});

test("a pending template is valid but never publication-ready", () => {
  const f = fixtureRepo();
  const tpl = join(f.dir, "candidate-template.yaml");
  copyFileSync(join(ROOT, "releases/examples/candidate-template.yaml"), tpl);
  ok(run(["release", "v0.1.0-rc.1", "--descriptor", tpl], { repo: f.dir, config: f.config }));
  rejects(
    run(["release", "v0.1.0-rc.1", "--descriptor", tpl, "--publication-ready"], {
      repo: f.dir,
      config: f.config,
    }),
    /not publication-ready/,
  );
});
