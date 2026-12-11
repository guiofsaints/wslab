#!/usr/bin/env node
// WSLAB repository-convention checker (ADR-0014, CONTRIBUTING.md).
//
//   conventions.mjs branch <name>                   validate a work-branch name
//   conventions.mjs message <file> [--branch <name>] validate one complete commit message
//   conventions.mjs check                           validate branch + every introduced commit + CHANGELOG
//   conventions.mjs release <version> [--descriptor <file>] [--publication-ready]
//
// `check` inputs (environment): BRANCH_NAME, HEAD_REF (default HEAD),
// EVENT_NAME (push | pull_request | empty for a local run), BASE_REF (a pull
// request's target-branch commit) and BEFORE_REF (a push event's previous
// SHA, all zeros for a new branch).
// The validated commit range is ALWAYS <adoption baseline>..HEAD_REF, so no
// input can narrow it. The trusted event inputs select only the reviewed
// increment for the CHANGELOG rule; missing, unrelated or inconsistent
// inputs fail. Every git value is passed as an argument vector, never through
// a shell. Options --repo and --config exist for isolated fixture repositories.
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const COMMITLINT = resolve(ROOT, "node_modules/.bin/commitlint");

class Failure extends Error {}
const fail = (msg) => {
  throw new Failure(msg);
};

function parseArgs(argv) {
  const opts = {
    repo: process.cwd(),
    config: resolve(ROOT, "config/repository-conventions.json"),
    positional: [],
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--repo") opts.repo = resolve(argv[++i]);
    else if (a === "--config") opts.config = resolve(argv[++i]);
    else if (a === "--branch") opts.branch = argv[++i];
    else if (a === "--descriptor") opts.descriptor = argv[++i];
    else if (a === "--publication-ready") opts.publicationReady = true;
    else opts.positional.push(a);
  }
  return opts;
}

function git(repo, args, { allowFail = false, input } = {}) {
  const r = spawnSync("git", ["-C", repo, ...args], {
    encoding: "utf8",
    input,
    maxBuffer: 64 << 20,
  });
  if (r.status !== 0 && !allowFail)
    fail(`git ${args.join(" ")} failed: ${(r.stderr || "").trim()}`);
  return r.status === 0 ? r.stdout : null;
}
const resolveCommit = (repo, ref) =>
  git(repo, ["rev-parse", "--verify", "--quiet", `${ref}^{commit}`], { allowFail: true })?.trim() ??
  null;
const isAncestor = (repo, a, b) =>
  spawnSync("git", ["-C", repo, "merge-base", "--is-ancestor", a, b]).status === 0;

// ---------------------------------------------------------------------------
export function checkBranch(cfg, name) {
  if (!name) fail("no branch name: pass BRANCH_NAME (a detached HEAD has no branch to validate)");
  if (name === "HEAD" || name.startsWith("refs/"))
    fail(`"${name}" is not a branch name; pass the real source branch`);
  if (name.length > cfg.branch.maxLength)
    fail(`branch "${name}" exceeds ${cfg.branch.maxLength} characters`);
  const r = spawnSync("git", ["check-ref-format", "--branch", name], { encoding: "utf8" });
  if (r.status !== 0) fail(`branch "${name}" is not a valid Git branch name`);
  if (!new RegExp(cfg.branch.pattern).test(name)) {
    fail(
      `branch "${name}" must match <type>/wslab-pNN[-x]-<kebab-description> (or be ${cfg.integrationBranch}); see CONTRIBUTING.md`,
    );
  }
}

export function lintMessage(message, label) {
  const r = spawnSync(COMMITLINT, ["--config", resolve(ROOT, "commitlint.config.mjs")], {
    cwd: ROOT,
    input: message,
    encoding: "utf8",
  });
  if (r.error) {
    const what =
      r.error.code === "ENOENT" ? "commitlint is not installed" : "commitlint could not run";
    fail(
      `${what} (${r.error.code ?? r.error.message} at ${COMMITLINT}); run make bootstrap (pnpm install --frozen-lockfile), then retry`,
    );
  }
  if (r.status !== 0) fail(`${label} violates the commit policy:\n${(r.stdout + r.stderr).trim()}`);
}

const headerType = (msg) => /^([a-z]+)(\([^)]*\))?(!)?: /.exec(msg)?.slice(1) ?? [];

// ---------------------------------------------------------------------------
function exceptionFor(cfg, branch) {
  return cfg.historicalExceptions.find((e) => e.ref === `refs/heads/${branch}`);
}

function integrationTip(repo, cfg) {
  for (const ref of [
    `refs/remotes/origin/${cfg.integrationBranch}`,
    `refs/heads/${cfg.integrationBranch}`,
  ]) {
    const sha = resolveCommit(repo, ref);
    if (sha) return sha;
  }
  return null;
}

export function deriveRange(repo, cfg, env) {
  const baseline = cfg.adoption.baseline;
  const headRef = env.HEAD_REF || "HEAD";
  const head = resolveCommit(repo, headRef);
  if (!head) fail(`HEAD_REF "${headRef}" does not resolve to a commit`);

  let branch = env.BRANCH_NAME;
  if (!branch) {
    if (env.HEAD_REF) fail("BRANCH_NAME is required when HEAD_REF is given");
    branch = git(repo, ["symbolic-ref", "--quiet", "--short", "HEAD"], { allowFail: true })?.trim();
    if (!branch) fail("detached HEAD: pass BRANCH_NAME with the real source branch");
  }

  const exception = exceptionFor(cfg, branch);
  if (exception) {
    if (head !== exception.sha) {
      fail(
        `${branch} is a frozen pre-adoption ref at ${exception.sha}; new commit ${head} is not allowed there (${exception.reason})`,
      );
    }
    return { branch, head, exception, commits: [], changelogBase: null };
  }
  checkBranch(cfg, branch);

  if (!resolveCommit(repo, baseline)) {
    fail(
      `adoption baseline ${baseline} is missing from this clone (shallow or truncated history): fetch full history`,
    );
  }
  if (!isAncestor(repo, baseline, head)) {
    fail(
      `${head} does not descend from the adoption baseline ${baseline}: unrelated or truncated history`,
    );
  }
  const shallow = git(repo, ["rev-parse", "--is-shallow-repository"]).trim() === "true";
  const lines = git(repo, ["rev-list", "--parents", "--reverse", `${baseline}..${head}`])
    .trim()
    .split("\n")
    .filter(Boolean);
  const commits = lines.map((l) => {
    const [sha, ...parents] = l.split(" ");
    return { sha, parents };
  });
  if (commits.length === 0) {
    fail(
      `empty range ${baseline}..${head}: no introduced commit to validate (validate an intended message with "message")`,
    );
  }
  if (shallow) {
    const boundary = new Set(readShallow(repo));
    if (commits.some((c) => boundary.has(c.sha)))
      fail("the range crosses a shallow boundary: fetch full history");
  }

  const changelogBase = deriveChangelogBase(repo, cfg, env, { branch, head, baseline });
  return { branch, head, commits, changelogBase };
}

const FULL_SHA = /^[0-9a-f]{40}$/;
const ZERO_SHA = /^0{40}$/;
const mergeBase = (repo, a, b) => git(repo, ["merge-base", a, b]).trim();

// The CHANGELOG increment is the change introduced by the current trusted
// event, never the whole post-adoption history: a pull request is checked
// against its target-branch base, a push against the SHA the ref had before.
function deriveChangelogBase(repo, cfg, env, { branch, head, baseline }) {
  const event = env.EVENT_NAME || "";
  if (event && event !== "push" && event !== "pull_request")
    fail(
      `EVENT_NAME "${event}" is not supported: use push, pull_request or leave it empty locally`,
    );
  if (env.BASE_REF && env.BEFORE_REF)
    fail("BASE_REF (pull request) and BEFORE_REF (push) are exclusive inputs");
  if (event === "pull_request" && !env.BASE_REF)
    fail("a pull_request check needs BASE_REF, the trusted target-branch commit");
  if (event === "push" && !env.BEFORE_REF)
    fail("a push check needs BEFORE_REF, the event's previous SHA (all zeros for a new branch)");

  const mainTip = integrationTip(repo, cfg);
  const mainBase = () =>
    mainTip && isAncestor(repo, baseline, mainTip) ? mergeBase(repo, mainTip, head) : baseline;

  if (env.BASE_REF) {
    const base = resolveCommit(repo, env.BASE_REF);
    if (!base) fail(`BASE_REF "${env.BASE_REF}" does not resolve to a commit`);
    if (!isAncestor(repo, baseline, base))
      fail(`BASE_REF ${base} does not descend from the adoption baseline`);
    const onIntegration = mainTip ? isAncestor(repo, base, mainTip) : base === baseline;
    if (!onIntegration) {
      fail(
        `BASE_REF ${base} is neither the adoption baseline nor a commit of ${cfg.integrationBranch}; it cannot select the reviewed range`,
      );
    }
    return mergeBase(repo, base, head);
  }

  if (env.BEFORE_REF) {
    const before = env.BEFORE_REF;
    if (!FULL_SHA.test(before)) fail(`BEFORE_REF "${before}" must be a full commit SHA`);
    // A new branch: its increment is everything the integration branch lacks.
    if (ZERO_SHA.test(before)) return branch === cfg.integrationBranch ? baseline : mainBase();
    const previous = resolveCommit(repo, before);
    if (!previous) fail(`BEFORE_REF ${before} is not in this clone: fetch full history`);
    if (isAncestor(repo, previous, head)) {
      if (isAncestor(repo, baseline, previous)) return previous;
      if (isAncestor(repo, previous, baseline)) return baseline; // the ref predates adoption
      fail(`BEFORE_REF ${previous} is unrelated to the adoption baseline`);
    }
    if (branch === cfg.integrationBranch) {
      fail(
        `${branch} moved from ${previous} to ${head} without fast-forward: integrated history is never rewritten`,
      );
    }
    // A work branch rebased onto a newer integration branch: check again
    // everything that the integration branch does not have.
    return mainBase();
  }

  // Local run without an event: the work not yet on the integration branch.
  return mainBase();
}

function readShallow(repo) {
  const path = resolve(repo, git(repo, ["rev-parse", "--git-path", "shallow"]).trim());
  try {
    return readFileSync(path, "utf8").split("\n").filter(Boolean);
  } catch {
    return [];
  }
}

// ---------------------------------------------------------------------------
const normalize = (s) => s.replace(/\s+/g, " ").trim();

export function unreleasedSection(text) {
  const m = /^## \[Unreleased\][^\n]*\n([\s\S]*?)(?=^## |(?![\s\S]))/m.exec(text);
  return m ? m[1] : null;
}

// Closed WSLAB version syntax: vX.Y.Z or vX.Y.Z-rc.N (N >= 1).
export function parseVersion(v) {
  const m = /^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-rc\.([1-9]\d*))?$/.exec(v);
  return m
    ? { core: [m[1], m[2], m[3]].map(Number), rc: m[4] === undefined ? null : Number(m[4]) }
    : null;
}

// SemVer 2.0.0 precedence for that syntax: core version first, a release
// candidate before its stable version, candidates by their numeric N.
export function compareVersions(a, b) {
  for (let i = 0; i < 3; i++) if (a.core[i] !== b.core[i]) return a.core[i] - b.core[i];
  if (a.rc === b.rc) return 0;
  if (a.rc === null) return 1;
  if (b.rc === null) return -1;
  return a.rc - b.rc;
}

/** Fails unless `version` has higher precedence than every existing version tag. */
function requireAdvance(version, tags) {
  const v = parseVersion(version);
  for (const t of tags) {
    const parsed = parseVersion(t);
    if (parsed && compareVersions(v, parsed) <= 0)
      fail(`${version} does not advance beyond existing tag ${t}`);
  }
}

// A release section is either published (its tag exists) or the single
// version declared in release.prepared of the conventions configuration,
// frozen before the build and tagged later on the accepted source commit.
export function validateChangelogStructure(cfg, text, tags) {
  const h2 = [...text.matchAll(/^## (.*)$/gm)].map((m) => m[1].trim());
  if (h2[0] !== "[Unreleased]")
    fail("CHANGELOG.md: the first release heading must be ## [Unreleased]");
  const prepared = cfg.release.prepared ?? null;
  if (prepared !== null && !parseVersion(prepared))
    fail(`release.prepared "${prepared}" must be vX.Y.Z or vX.Y.Z-rc.N`);
  const pending = prepared !== null && !tags.includes(prepared);
  const seen = new Set();
  for (const [i, h] of h2.slice(1).entries()) {
    const m = /^\[(\d+\.\d+\.\d+(?:-rc\.[1-9]\d*)?)\] - (\d{4}-\d{2}-\d{2})$/.exec(h);
    if (!m) fail(`CHANGELOG.md: release heading "## ${h}" must be "## [X.Y.Z] - YYYY-MM-DD"`);
    const version = `v${m[1]}`;
    if (seen.has(version)) fail(`CHANGELOG.md: "## ${h}" appears twice`);
    seen.add(version);
    if (tags.includes(version)) continue;
    if (!pending || version !== prepared) {
      fail(
        `CHANGELOG.md: "## ${h}" names a release without the tag ${version} and is not the version declared in release.prepared`,
      );
    }
    if (i !== 0)
      fail(`CHANGELOG.md: the prepared section ${version} must directly follow ## [Unreleased]`);
  }
  if (pending) {
    requireAdvance(prepared, tags);
    if (!parseVersion(prepared).rc && !seen.has(prepared))
      fail(`CHANGELOG.md has no section frozen for the prepared release ${prepared}`);
  }
  for (const m of text.matchAll(/^### (.*)$/gm)) {
    if (!cfg.changelog.sections.includes(m[1].trim()))
      fail(`CHANGELOG.md: unknown section "### ${m[1]}"`);
  }
  // Every category heading must carry at least one entry.
  const blocks = text.split(/^(?=##+ )/m);
  for (const b of blocks) {
    if (/^### /.test(b) && !/^\s*[-*] \S/m.test(b.replace(/^### .*\n/, ""))) {
      fail(`CHANGELOG.md: empty section "${b.split("\n")[0]}"`);
    }
  }
}

export function checkChangelog(repo, cfg, range) {
  const path = cfg.changelog.path;
  const headText = git(repo, ["show", `${range.head}:${path}`], { allowFail: true });
  if (headText === null) fail(`${path} is missing at ${range.head}`);
  const tags = (git(repo, ["tag", "--list", "v*"]) || "").split("\n").filter(Boolean);
  validateChangelogStructure(cfg, headText, tags);

  const base = range.changelogBase;
  const reviewed = range.commits.filter(
    (c) => base === cfg.adoption.baseline || !isAncestor(repo, c.sha, base),
  );
  const reasons = [];
  for (const c of reviewed) {
    const msg = git(repo, ["log", "-1", "--format=%B", c.sha]);
    const [type, , bang] = headerType(msg);
    if (cfg.changelog.requiredForTypes.includes(type))
      reasons.push(`${c.sha.slice(0, 12)} is ${type}`);
    if (bang || /^BREAKING CHANGE: /m.test(msg)) reasons.push(`${c.sha.slice(0, 12)} is breaking`);
  }
  const files = git(repo, ["diff", "--name-only", base, range.head]).split("\n").filter(Boolean);
  for (const f of files) {
    if (
      cfg.changelog.releaseVisiblePaths.some((p) => (p.endsWith("/") ? f.startsWith(p) : f === p))
    ) {
      reasons.push(`changes ${f}`);
      break;
    }
  }
  if (reasons.length === 0) return { required: false, reasons };
  const baseText = git(repo, ["show", `${base}:${path}`], { allowFail: true }) ?? "";
  const before = normalize(unreleasedSection(baseText) ?? "");
  const after = normalize(unreleasedSection(headText) ?? "");
  if (!/[-*] \S/.test(unreleasedSection(headText) ?? "") || before === after) {
    fail(
      `${path}: the reviewed increment needs a substantive ## [Unreleased] entry (${reasons.slice(0, 3).join("; ")}); whitespace-only edits do not count`,
    );
  }
  return { required: true, reasons };
}

// ---------------------------------------------------------------------------
export function checkRelease(repo, cfg, version, opts = {}) {
  if (!new RegExp(cfg.release.versionPattern).test(version || "")) {
    fail(
      `release version "${version}" must be vX.Y.Z or vX.Y.Z-rc.N (N >= 1), SemVer 2.0.0 without build metadata`,
    );
  }
  if (resolveCommit(repo, `refs/tags/${version}`))
    fail(`tag ${version} already exists: published tags are immutable and never reused`);
  const tags = (git(repo, ["tag", "--list", "v*"]) || "").split("\n").filter(Boolean);
  requireAdvance(version, tags);
  const text = readFileSync(resolve(repo, cfg.changelog.path), "utf8");
  validateChangelogStructure(cfg, text, tags);
  const plain = version.slice(1).replace(/\./g, "\\.");
  const frozen = new RegExp(`^## \\[${plain}\\] - \\d{4}-\\d{2}-\\d{2}$`, "m").test(text);
  if (!parseVersion(version).rc) {
    if (!frozen)
      fail(
        `CHANGELOG.md has no "## [${version.slice(1)}] - YYYY-MM-DD" section frozen for ${version}`,
      );
    if (cfg.release.prepared !== version)
      fail(
        `${version} is not the version declared in release.prepared of the conventions configuration`,
      );
  } else if (!frozen && !/[-*] \S/.test(unreleasedSection(text) ?? "")) {
    fail(`CHANGELOG.md ## [Unreleased] is empty: nothing to release as ${version}`);
  }
  if (opts.descriptor) {
    const r = spawnSync(
      "go",
      ["run", "./ops/wslabctl", "validate-release", resolve(opts.descriptor)],
      { cwd: ROOT, encoding: "utf8" },
    );
    if (r.status !== 0)
      fail(`release descriptor ${opts.descriptor} is invalid: ${(r.stderr || "").trim()}`);
    if (opts.publicationReady) {
      const d = readFileSync(resolve(opts.descriptor), "utf8");
      if (!/^status: candidate$/m.test(d) || /\bpending\b/.test(d.replace(/^#.*$/gm, ""))) {
        fail(
          `release descriptor ${opts.descriptor} is not publication-ready: it is a template or carries pending references`,
        );
      }
      // A local rehearsal inventory (WSLAB-P06) names local images or the
      // fixture repository key: never publication-ready.
      const images = [...d.matchAll(/\bimage:\s*([^,}\s]+)/g)]
        .map((m) => m[1])
        .filter((i) => i !== "not_applicable");
      const local = images.filter(
        (i) => !/^[a-z0-9-]+(\.[a-z0-9-]+)+(:[0-9]+)?\//.test(i) || /^localhost[:/]/.test(i),
      );
      if (local.length > 0 || /repositoryKey:\s*github:0\b/.test(d)) {
        fail(
          `release descriptor ${opts.descriptor} is not publication-ready: local-only images or fixture repository (${local.join(", ") || "github:0"})`,
        );
      }
      // The one publication target is the registry of the cloud target lock,
      // for the one repository that lock names. The descriptor is checked
      // against both: release id, repository key, image paths and the
      // dispatcher bound to the worker digest.
      const lock = JSON.parse(
        readFileSync(resolve(ROOT, "infra/gcp/study/target.lock.json"), "utf8"),
      );
      const p = spawnSync(
        "go",
        [
          "run",
          "./ops/wslabctl",
          "publication-ready",
          "-repository-key",
          lock.repositoryKey,
          "-registry",
          `${lock.region}-docker.pkg.dev/${lock.projectId}/wslab/`,
          resolve(opts.descriptor),
        ],
        { cwd: ROOT, encoding: "utf8" },
      );
      if (p.status !== 0)
        fail(
          `release descriptor ${opts.descriptor} is not publication-ready: ${(p.stderr || "").trim()}`,
        );
    }
  } else if (opts.publicationReady) {
    fail("--publication-ready requires --descriptor <file>");
  }
}

// ---------------------------------------------------------------------------
function main() {
  const opts = parseArgs(process.argv.slice(2));
  const cfg = JSON.parse(readFileSync(opts.config, "utf8"));
  const [cmd, arg] = opts.positional;
  switch (cmd) {
    case "branch":
      checkBranch(cfg, arg);
      console.log(`branch ${arg}: OK`);
      break;
    case "message": {
      if (!arg) fail("message: pass the commit message file");
      if (opts.branch) checkBranch(cfg, opts.branch);
      lintMessage(readFileSync(arg, "utf8"), "commit message");
      console.log("message: OK");
      break;
    }
    case "check": {
      const range = deriveRange(opts.repo, cfg, process.env);
      if (range.exception) {
        console.log(
          `check-conventions: ${range.branch} is the frozen historical exception ${range.exception.sha} (not compliant history; no new commits allowed)`,
        );
        break;
      }
      for (const c of range.commits) {
        if (c.parents.length > 1)
          fail(`${c.sha} is a merge commit: integration is rebase-only with linear history`);
        lintMessage(git(opts.repo, ["log", "-1", "--format=%B", c.sha]), `commit ${c.sha}`);
      }
      const cl = checkChangelog(opts.repo, cfg, range);
      console.log(
        `check-conventions: branch ${range.branch} OK; ${range.commits.length} commit(s) after adoption baseline ${cfg.adoption.baseline.slice(0, 12)} validated:`,
      );
      for (const c of range.commits) console.log(`  ${c.sha}`);
      console.log(
        cl.required
          ? `check-conventions: CHANGELOG entry present for ${range.changelogBase.slice(0, 12)}..${range.head.slice(0, 12)} (${cl.reasons.length} trigger(s))`
          : `check-conventions: no CHANGELOG entry required for ${range.changelogBase.slice(0, 12)}..${range.head.slice(0, 12)}`,
      );
      break;
    }
    case "release":
      checkRelease(opts.repo, cfg, arg, opts);
      console.log(
        `release ${arg}: policy checks OK (read-only; no tag, release or publication was created)`,
      );
      break;
    default:
      fail("usage: conventions.mjs branch|message|check|release ... (see header comment)");
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  try {
    main();
  } catch (e) {
    if (e instanceof Failure) {
      console.error(`conventions: ${e.message}`);
      process.exit(1);
    }
    throw e;
  }
}
