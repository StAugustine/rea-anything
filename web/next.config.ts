import type { NextConfig } from "next";

const apiOrigin = process.env.API_ORIGIN ?? "http://127.0.0.1:8080";
const forwardedBodyLimitBytes = 128 * 1024 * 1024;

const config: NextConfig = {
  poweredByHeader: false,
  output: "standalone",
  compress: false,
  agentRules: false,
  reactStrictMode: true,
  experimental: { proxyClientMaxBodySize: forwardedBodyLimitBytes },
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${apiOrigin}/api/:path*` }];
  },
};

export default config;
