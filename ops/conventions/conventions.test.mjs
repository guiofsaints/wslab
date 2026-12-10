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
  // Fixtures start with nothing prepared, whatever this checkout declares
  // (a release-preparation commit sets release.prepared in the real file);
  // the prepared-release tests declare their own version (withPrepared).
  cfg.release.prepared = null;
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

test("a missing commitlint install fails with the install command, not a TypeError", () => {
  // A copy of the checker whose root has no node_modules, as in a fresh clone or worktree.
  const root = tmp();
  for (const f of [
    "ops/conventions/conventions.mjs",
    "commitlint.config.mjs",
    "config/repository-conventions.json",
  ]) {
    mkdirSync(dirname(join(root, f)), { recursive: true });
    copyFileSync(join(ROOT, f), join(root, f));
  }
  const msg = join(tmp(), "MSG");
  writeFileSync(msg, "chore(repo): enforce contribution and release conventions" + REFS);
  const r = spawnSync(
    process.execPath,
    [join(root, "ops/conventions/conventions.mjs"), "message", msg],
    { encoding: "utf8" },
  );
  const out = r.stdout + r.stderr;
  assert.notEqual(r.status, 0, out);
  assert.match(out, /commitlint is not installed/);
  assert.match(out, /make bootstrap/);
  assert.doesNotMatch(out, /TypeError/);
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

test("a local-only candidate descriptor is never publication-ready", () => {
  const f = fixtureRepo();
  const d = join(f.dir, "local-candidate.yaml");
  const dig = (c) => "sha256:" + c.repeat(64);
  // The dispatcher is the worker image at the worker digest, with the
  // worker's attestation and scan; the migration runs the api image. The
  // observed facts (platform, command, attestation, scan, build run) are
  // what the publication step reads back (RDV2-WS-P07-A25).
  const commands = {
    api: '["/usr/local/bin/api"]',
    web: '["docker-entrypoint.sh", "node", "apps/web/server.js"]',
    entry: '["/docker-entrypoint.sh", "nginx", "-g", "daemon off;"]',
    worker: '["/usr/local/bin/worker"]',
    dispatcher: '["/usr/local/bin/dispatcher"]',
  };
  const scan = (c) =>
    `{critical: 0, high: 1, medium: 2, low: 0, negligible: 0, unknown: 0, blocking: 0, report: "${dig(c)}"}`;
  const comps = ["api", "web", "entry", "worker", "dispatcher"]
    .map(
      (n, i) =>
        `  - {name: ${n}, implementation: implemented, image: rdv2-${n === "dispatcher" ? "worker" : n}, digest: "${dig("abcdd"[i])}", ` +
        `platform: linux/amd64, command: ${commands[n]}, provenance: "${dig("12344"[i])}", scan: ${scan("56788"[i])}}`,
    )
    .join("\n");
  const body = (key, img, id = "local-0123456789ab") =>
    `schemaVersion: rdv2.release/v1alpha1\nstatus: candidate\nreleaseId: ${id}\nsource:\n  repositoryKey: ${key}\n` +
    `  ref: refs/heads/main\n  revision: ${"a".repeat(40)}\n  state: clean\n  contentDigest: ${dig("f")}\n` +
    `build:\n  workflow: .github/workflows/publish-candidate.yml\n` +
    `  run: https://github.com/guiofsaints/rdv2-lab/actions/runs/1/attempts/1\n  publishedAt: "2026-12-10T12:00:00Z"\n` +
    `scanner:\n  tool: github.com/anchore/grype@v0.122.1\n  databaseSchema: v6.1.3\n` +
    `  databaseBuilt: "2026-12-10T04:00:00Z"\n  policy: block-fixable-critical-high-or-known-exploited\n` +
    `components:\n` +
    comps.replaceAll("image: rdv2-", `image: ${img}rdv2-`) +
    `\nmigration: {image: ${img}rdv2-api, digest: "${dig("a")}", command: ["/usr/local/bin/migrate"]}` +
    `\nversions:\n  contract: 0.4.0\n  schema: "8"\n  workflow: not_applicable\n  agent: not_applicable\n` +
    `promotion:\n  path: [main-revision, immutable-candidate, ephemeral-staging, main-production]\n  evidence: artifacts/evidence/v0.1.0/\n`;
  writeFileSync(d, body("github:1485075807", ""));
  rejects(
    run(["release", "v0.1.0-rc.1", "--descriptor", d, "--publication-ready"], {
      repo: f.dir,
      config: f.config,
    }),
    /local-only/,
  );
  writeFileSync(d, body("github:0", "registry.example.test/rdv2/"));
  rejects(
    run(["release", "v0.1.0-rc.1", "--descriptor", d, "--publication-ready"], {
      repo: f.dir,
      config: f.config,
    }),
    /local-only/,
  );
  // Publication-ready means a candidate of the locked repository in the
  // locked registry, named after its own main revision.
  const lock = JSON.parse(readFileSync(join(ROOT, "infra/gcp/study/target.lock.json"), "utf8"));
  const registry = `${lock.region}-docker.pkg.dev/${lock.projectId}/rdv2/`;
  const ready = (key, img, id) => {
    writeFileSync(d, body(key, img, id));
    return run(["release", "v0.1.0-rc.1", "--descriptor", d, "--publication-ready"], {
      repo: f.dir,
      config: f.config,
    });
  };
  rejects(
    ready(lock.repositoryKey, "registry.example.test/rdv2/", "main-aaaaaaaaaaaa"),
    /is not .*docker\.pkg\.dev/,
  );
  rejects(ready(lock.repositoryKey, registry, "local-0123456789ab"), /releaseId/);
  rejects(ready(lock.repositoryKey, registry, "main-bbbbbbbbbbbb"), /releaseId/);
  rejects(ready(`${lock.repositoryKey}0`, registry, "main-aaaaaaaaaaaa"), /publishing repository/);
  ok(ready(lock.repositoryKey, registry, "main-aaaaaaaaaaaa"));
  // A blocking finding or a missing scan keeps the descriptor unpublishable.
  const variant = (from, to) => {
    writeFileSync(d, body(lock.repositoryKey, registry, "main-aaaaaaaaaaaa").replace(from, to));
    return run(["release", "v0.1.0-rc.1", "--descriptor", d, "--publication-ready"], {
      repo: f.dir,
      config: f.config,
    });
  };
  rejects(variant("blocking: 0", "blocking: 1"), /blocking findings/);
  rejects(variant(/scanner:\n(  .*\n){4}/, ""), /scanner is missing/);
});

// --- RDV2-WS-P02-A: prepared releases (G01) ---------------------------------
const STABLE = "\n## [0.1.0] - 2026-12-20\n\n### Added\n\n- Foundation.\n";
const prepared = (cl, version) =>
  cl.replace("## [Unreleased]\n\n### Added\n\n- Foundation.\n", `## [Unreleased]\n${version}`);

function withPrepared(f, version) {
  const cfg = structuredClone(f.cfg);
  cfg.release.prepared = version;
  const config = join(tmp(), "conventions.json");
  writeFileSync(config, JSON.stringify(cfg));
  return config;
}

test("G01 a declared prepared stable release passes before its tag exists", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", "chore/rdv2-ws-p08-release-v0-1-0");
  // State 1: nothing prepared yet.
  rejects(run(["release", "v0.1.0"], { repo: f.dir, config: f.config }), /no "## \[0\.1\.0\]/);
  // State 2: the version is selected and its section frozen, without a tag.
  commit(f.dir, "chore(release): prepare v0.1.0" + REFS, {
    "CHANGELOG.md": prepared(CHANGELOG, STABLE),
  });
  const config = withPrepared(f, "v0.1.0");
  ok(run(["release", "v0.1.0"], { repo: f.dir, config }));
  ok(run(["check"], { repo: f.dir, config }));
  // The same section without the declaration is an invented release.
  rejects(run(["check"], { repo: f.dir, config: f.config }), /without the tag v0\.1\.0/);
  rejects(run(["release", "v0.1.0"], { repo: f.dir, config: f.config }), /release\.prepared/);
  // State 3: the tag exists; the section is history and the tag is never reused.
  git(f.dir, "tag", "-a", "v0.1.0", "-m", "fixture");
  rejects(run(["release", "v0.1.0"], { repo: f.dir, config }), /already exists/);
  ok(run(["check"], { repo: f.dir, config }));
  ok(run(["check"], { repo: f.dir, config: f.config }));
});

test("G01 untagged historical or undeclared extra sections still fail", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", "chore/rdv2-ws-p08-release-v0-1-0");
  const config = withPrepared(f, "v0.1.0");
  commit(f.dir, "chore(release): prepare v0.1.0" + REFS, {
    "CHANGELOG.md":
      prepared(CHANGELOG, STABLE) + "\n## [0.0.9] - 2026-12-01\n\n### Added\n\n- Older.\n",
  });
  rejects(run(["check"], { repo: f.dir, config }), /without the tag v0\.0\.9/);
  const g = fixtureRepo();
  git(g.dir, "switch", "-q", "-c", "chore/rdv2-ws-p08-release-v0-1-0");
  commit(g.dir, "chore(release): prepare v0.1.0" + REFS, {
    "CHANGELOG.md": prepared(
      CHANGELOG,
      "\n## [0.2.0] - 2026-12-21\n\n### Added\n\n- Next.\n" + STABLE,
    ),
  });
  rejects(run(["check"], { repo: g.dir, config: withPrepared(g, "v0.1.0") }), /v0\.2\.0/);
  // A declared stable version needs its frozen section.
  const h = fixtureRepo();
  git(h.dir, "switch", "-q", "-c", "chore/rdv2-ws-p08-release-v0-1-0");
  commit(h.dir, "docs(docs): describe x" + REFS, { "a.md": "a\n" });
  rejects(run(["check"], { repo: h.dir, config: withPrepared(h, "v0.1.0") }), /prepared/);
});

// --- RDV2-WS-P02-A: version precedence (G02) --------------------------------
test("G02 release candidates and stable versions follow SemVer precedence", () => {
  const cases = [
    [null, "v0.1.0-rc.1", true],
    ["v0.1.0-rc.2", "v0.1.0-rc.3", true],
    ["v0.1.0-rc.9", "v0.1.0-rc.10", true],
    ["v0.1.0-rc.2", "v0.1.0-rc.1", false],
    ["v0.1.0", "v0.1.0-rc.1", false],
    ["v0.1.0-rc.2", "v0.1.0", true],
    ["v0.1.0", "v0.1.0", false],
    ["v0.2.0", "v0.1.9", false],
    ["v1.0.0", "v0.9.0-rc.1", false],
  ];
  for (const [existing, proposed, pass] of cases) {
    const f = fixtureRepo();
    git(f.dir, "switch", "-q", "-c", "chore/rdv2-ws-p08-release-candidate");
    let config = f.config;
    if (!proposed.includes("-rc.")) {
      commit(f.dir, "chore(release): prepare" + REFS, {
        "CHANGELOG.md": prepared(
          CHANGELOG,
          `\n## [${proposed.slice(1)}] - 2026-12-20\n\n### Added\n\n- Foundation.\n`,
        ),
      });
      config = withPrepared(f, proposed);
    }
    if (existing) git(f.dir, "tag", "-a", existing, "-m", "fixture", f.baseline);
    const r = run(["release", proposed], { repo: f.dir, config });
    if (pass) ok(r);
    else rejects(r, /does not advance|already exists/);
  }
});

// --- RDV2-WS-P02-A: changelog range per trusted event (G03) ------------------
const ZERO = "0".repeat(40);

test("G03 consecutive main pushes each need their own CHANGELOG entry", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", "main");
  const first = commit(f.dir, "feat(api): add contact read" + REFS, {
    "x.go": "package x\n",
    "CHANGELOG.md": clEntry("Contact read."),
  });
  const push = (head, before) =>
    run(["check"], {
      repo: f.dir,
      config: f.config,
      env: { EVENT_NAME: "push", BRANCH_NAME: "main", HEAD_REF: head, BEFORE_REF: before },
    });
  ok(push(first, f.baseline));
  const second = commit(f.dir, "feat(api): add contact list" + REFS, { "y.go": "package x\n" });
  rejects(push(second, first), /CHANGELOG/);
  git(f.dir, "switch", "-q", "-c", "alt", first);
  const secondWithEntry = commit(f.dir, "feat(api): add contact list" + REFS, {
    "y.go": "package x\n",
    "CHANGELOG.md": clEntry("Contact read.\n- Contact list."),
  });
  ok(push(secondWithEntry, first));
  // A rewritten main is never accepted as a narrower increment.
  rejects(push(secondWithEntry, second), /without fast-forward/);
});

test("G03 trusted inputs are required and consistent", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", "main");
  const head = commit(f.dir, "docs(docs): describe x" + REFS, { "a.md": "a\n" });
  const env = (extra) => ({ BRANCH_NAME: "main", HEAD_REF: head, ...extra });
  const check = (extra) => run(["check"], { repo: f.dir, config: f.config, env: env(extra) });
  rejects(check({ EVENT_NAME: "push" }), /BEFORE_REF/);
  rejects(check({ EVENT_NAME: "pull_request" }), /BASE_REF/);
  rejects(check({ EVENT_NAME: "push", BEFORE_REF: "f".repeat(40) }), /not in this clone/);
  rejects(check({ EVENT_NAME: "push", BEFORE_REF: "main" }), /full commit SHA/);
  rejects(check({ EVENT_NAME: "push", BEFORE_REF: f.baseline, BASE_REF: f.baseline }), /exclusive/);
  rejects(check({ EVENT_NAME: "workflow_dispatch" }), /not supported/);
  ok(check({ EVENT_NAME: "push", BEFORE_REF: ZERO })); // creation of main
});

test("G03 first push and rebased work branches use the increment main lacks", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", "main");
  const mainTip = commit(f.dir, "docs(docs): describe main" + REFS, { "m.md": "m\n" });
  git(f.dir, "switch", "-q", "-c", VALID_BRANCH);
  const a = commit(f.dir, "fix(api): handle x" + REFS, { "x.go": "package x\n" });
  const push = (head, before) =>
    run(["check"], {
      repo: f.dir,
      config: f.config,
      env: { EVENT_NAME: "push", BRANCH_NAME: VALID_BRANCH, HEAD_REF: head, BEFORE_REF: before },
    });
  rejects(push(a, ZERO), /CHANGELOG/); // first push: everything main lacks
  const b = commit(f.dir, "docs(docs): record x" + REFS, { "CHANGELOG.md": clEntry("X.") });
  ok(push(b, ZERO));
  ok(push(b, a)); // the second push only adds the entry
  // A work branch rebased onto a newer main (force-pushed) is checked against main again.
  git(f.dir, "switch", "-q", "main");
  const newer = commit(f.dir, "docs(docs): describe more" + REFS, { "n.md": "n\n" });
  git(f.dir, "switch", "-q", "-c", "rebased", newer);
  const a2 = commit(f.dir, "fix(api): handle x" + REFS, { "x.go": "package x\n" });
  rejects(push(a2, b), /CHANGELOG/);
  assert.notEqual(mainTip, newer);
});

test("G03 pull requests use the trusted base and its merge base", () => {
  const f = fixtureRepo();
  git(f.dir, "switch", "-q", "-c", "main");
  const mainTip = commit(f.dir, "feat(api): add x" + REFS, {
    "x.go": "package x\n",
    "CHANGELOG.md": clEntry("X."),
  });
  git(f.dir, "switch", "-q", "-c", VALID_BRANCH);
  const head = commit(f.dir, "fix(api): handle y" + REFS, { "y.go": "package x\n" });
  const pr = (base) =>
    run(["check"], {
      repo: f.dir,
      config: f.config,
      env: {
        EVENT_NAME: "pull_request",
        BRANCH_NAME: VALID_BRANCH,
        HEAD_REF: head,
        BASE_REF: base,
      },
    });
  rejects(pr(mainTip), /CHANGELOG/); // main's own entry does not cover the PR's fix
  rejects(pr(head), /neither the adoption baseline nor a commit of main/);
});
