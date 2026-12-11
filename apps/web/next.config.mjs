import path from "node:path";

/** @type {import("next").NextConfig} */
const config = {
  output: "standalone",
  // Trace from the monorepo root so workspace packages are included in the standalone output.
  outputFileTracingRoot: path.join(import.meta.dirname, "../.."),
  transpilePackages: ["@wslab/ui", "@wslab/api-client"],
  poweredByHeader: false,
  reactStrictMode: true,
};

export default config;
