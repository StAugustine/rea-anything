FROM eclipse-temurin:25-jdk-noble@sha256:4ddc1a8bdaf283421df5487411aff10b797ccf1e06a339041005114c8f489b5c AS jdk

FROM jdk AS fetch
ADD --checksum=sha256:2c2cd776db3c1f6a097ba418922378ac3649cadd5e844a6f5f088ae628a7be67 \
    https://github.com/NationalSecurityAgency/ghidra/releases/download/Ghidra_12.2_build/ghidra_12.2_PUBLIC_20261016.zip \
    /tmp/ghidra.zip
ADD --chmod=644 --checksum=sha256:6e5eacf500b64292bfb73c49797c1958f6ee44646e43e868039ae7feb573ff75 \
    https://github.com/1013503897/jadx-headless-mcp/releases/download/v0.7.1/jadx-headless-mcp-0.7.1-all.jar \
    /opt/jadx/jadx-headless-mcp-0.7.1-all.jar
RUN apt-get update \
    && apt-get install -y --no-install-recommends unzip \
    && rm -rf /var/lib/apt/lists/* \
    && unzip -q /tmp/ghidra.zip -d /opt \
    && mv /opt/ghidra_12.2_PUBLIC /opt/ghidra \
    && rm /tmp/ghidra.zip

FROM gradle:9-jdk25@sha256:a16370cdf4fab2bdec80810ba7f7d577fc2ce86eb1332b067031fcc19d947ed5 AS gradle

FROM node:24-bookworm-slim@sha256:873f586f3794f52281bd039bf02c048a0be08fde619338f9941bad1eb6b34530 AS base

FROM base AS natives
ARG TARGETARCH
COPY --from=jdk /opt/java/openjdk /opt/java/openjdk
COPY --from=gradle /opt/gradle /opt/gradle
COPY --from=fetch /opt/ghidra /opt/ghidra
ENV JAVA_HOME=/opt/java/openjdk
RUN if [ "$TARGETARCH" = "arm64" ]; then \
      apt-get update \
      && apt-get install -y --no-install-recommends build-essential bison flex \
      && rm -rf /var/lib/apt/lists/* \
      && cd /opt/ghidra/support/gradle \
      && /opt/gradle/bin/gradle --no-daemon buildNatives; \
    fi

FROM base AS rea
WORKDIR /opt/rea
COPY runner/rea-package.json package.json
COPY runner/rea-package-lock.json package-lock.json
RUN npm ci --omit=optional --omit=dev --ignore-scripts --no-audit --no-fund

FROM base AS dsh
WORKDIR /opt/dsh
COPY runner/dsh-package.json package.json
COPY runner/dsh-package-lock.json package-lock.json
RUN npm ci --omit=dev --ignore-scripts --no-audit --no-fund

FROM golang:1.27-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 AS gate
WORKDIR /src
COPY mcp-gate/ mcp-gate/
COPY mcp-findings/ mcp-findings/
COPY unpack/ unpack/
RUN CGO_ENABLED=0 go -C mcp-gate build -trimpath -ldflags="-s -w" -o /out/mcp-gate . \
    && CGO_ENABLED=0 go -C mcp-findings build -trimpath -ldflags="-s -w" -o /out/mcp-findings . \
    && CGO_ENABLED=0 go -C unpack build -trimpath -ldflags="-s -w" -o /out/unpack .

FROM base
RUN apt-get update \
    && apt-get install -y --no-install-recommends procps \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --uid 10001 --create-home --shell /usr/sbin/nologin runner \
    && install -d -o 10001 -g 10001 -m 0700 /scratch
COPY --from=jdk /opt/java/openjdk /opt/java/openjdk
COPY --from=natives /opt/ghidra /opt/ghidra
COPY --from=fetch /opt/jadx /opt/jadx
COPY --from=rea /opt/rea /opt/rea
COPY --from=dsh /opt/dsh /opt/dsh
COPY --from=gate /out/mcp-gate /out/mcp-findings /out/unpack /usr/local/bin/
COPY runner/dsh.patch.yml /etc/runner/dsh.patch.yml
COPY runner/profiles/ /etc/runner/profiles/
ENV JAVA_HOME=/opt/java/openjdk \
    GHIDRA_INSTALL_DIR=/opt/ghidra \
    REA_JADX_MCP_JAR=/opt/jadx/jadx-headless-mcp-0.7.1-all.jar \
    PATH=/opt/rea/node_modules/.bin:/opt/dsh/node_modules/.bin:/opt/java/openjdk/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    NARB_DISABLE_NATIVE_CACHE=1 \
    HOME=/home/runner
USER 10001:10001
WORKDIR /work
ENTRYPOINT ["rea"]
ARG REA_RUNNER_DIGEST=""
LABEL rea.runner-digest="${REA_RUNNER_DIGEST}"
