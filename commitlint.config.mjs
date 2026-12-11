// WSLAB commit-message policy (ADR-0014, CONTRIBUTING.md). The vocabulary and
// limits come from config/repository-conventions.json, the single source that
// the branch/range/changelog checker also reads. Project rules are stricter
// than Conventional Commits 1.0.0: a scope and a `Refs:` trailer are required,
// and a breaking change needs both `!` and a `BREAKING CHANGE:` footer.
import { readFileSync } from "node:fs";

const conventions = JSON.parse(
  readFileSync(new URL("./config/repository-conventions.json", import.meta.url), "utf8"),
);
const { types, scopes, headerMaxLength, refsTrailer, refsPattern } = conventions.commit;
const refsRe = new RegExp(refsPattern);
const breakingHeaderRe = /^[a-z]+(\([^)]*\))?!: /;
const breakingFooterRe = /^BREAKING CHANGE: \S/m;
const trailerLineRe = new RegExp(`^${refsTrailer}:[ \\t]*(.*)$`, "gm");

export default {
  extends: ["@commitlint/config-conventional"],
  // No message is exempt: merge, revert, fixup!, squash!, WIP and
  // version-only messages are linted like every other commit.
  defaultIgnores: false,
  plugins: [
    {
      rules: {
        "wslab-refs-trailer": ({ raw }) => {
          const values = [...(raw ?? "").matchAll(trailerLineRe)].map((m) => m[1].trim());
          if (values.length === 0) {
            return [
              false,
              `a "${refsTrailer}: <prompt id>" trailer is required (e.g. ${refsTrailer}: WSLAB-P02)`,
            ];
          }
          const bad = values.filter((v) => !refsRe.test(v));
          return [
            bad.length === 0,
            `${refsTrailer} must name a real prompt ID matching ${refsPattern}; got: ${bad.join(", ")}`,
          ];
        },
        "wslab-breaking-change": ({ header, raw }) => {
          const marked = breakingHeaderRe.test(header ?? "");
          const footer = breakingFooterRe.test(raw ?? "");
          if (marked && !footer) {
            return [
              false,
              'a "!" header requires an explanatory "BREAKING CHANGE: <impact and migration>" footer',
            ];
          }
          if (footer && !marked) {
            return [false, 'a "BREAKING CHANGE:" footer requires the "!" marker in the header'];
          }
          return [true];
        },
      },
    },
  ],
  rules: {
    "type-enum": [2, "always", types],
    "scope-enum": [2, "always", scopes],
    "scope-empty": [2, "never"],
    "scope-case": [2, "always", "lower-case"],
    "header-max-length": [2, "always", headerMaxLength],
    "subject-empty": [2, "never"],
    "subject-full-stop": [2, "never", "."],
    "body-leading-blank": [2, "always"],
    "footer-leading-blank": [2, "always"],
    "wslab-refs-trailer": [2, "always"],
    "wslab-breaking-change": [2, "always"],
  },
};
