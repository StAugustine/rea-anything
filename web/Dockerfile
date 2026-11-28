FROM node:24-bookworm-slim@sha256:873f586f3794f52281bd039bf02c048a0be08fde619338f9941bad1eb6b34530 AS base
ENV NEXT_TELEMETRY_DISABLED=1
RUN corepack enable

FROM base AS build
WORKDIR /app
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY . .
ARG API_ORIGIN
ARG SITE_URL
ENV API_ORIGIN=$API_ORIGIN SITE_URL=$SITE_URL
RUN test -n "$API_ORIGIN" && pnpm run build

FROM base
WORKDIR /app
ENV NODE_ENV=production HOSTNAME=0.0.0.0 PORT=3000
COPY --from=build /app/.next/standalone ./
COPY --from=build /app/.next/static ./.next/static
COPY --from=build /app/forwarded.mjs ./forwarded.mjs
USER 1000:1000
EXPOSE 3000
CMD ["node", "--import", "./forwarded.mjs", "server.js"]
