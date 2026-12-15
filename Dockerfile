# One image, five binaries: nothing lands in ~/.local/bin on this machine.

# awf v0.11.10 cannot preflight opencode v2: it runs `opencode auth list`
# without --format json and expects an "N credentials" footer that v2 dropped.
# v0.12.0 parses the JSON form and records the cost of every agent step.
FROM golang:1.24-bookworm AS awf-build
ENV GOTOOLCHAIN=auto
ARG AWF_REF=v0.12.0
RUN CGO_ENABLED=0 go install github.com/awf-project/cli/cmd/awf@${AWF_REF}

# bin/repos: the workflows that read the database (_propose-links) call it. Built here,
# statically, so the layer is the binary alone and nothing is fetched at run time.
FROM golang:1.24-bookworm AS repos-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal/ internal/
COPY cmd/repos/ cmd/repos/
COPY cmd/dots/ cmd/dots/
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/repos ./cmd/repos \
 && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/dots ./cmd/dots

# The sandbox test image (docs/runner.md): `docker build --target dev`. The default build below is
# still the production image, because the last stage wins when no target is named. The module cache
# is filled here, with network, so `go vet` and `go test` run offline in the container. Go builds
# test programs in GOTMPDIR, and some tests run scripts from TMPDIR: both must be executable, and /tmp
# of the sandbox is not, /work is. The test command creates the directory: `mkdir -p /work/.gotmp`.
FROM golang:1.24-bookworm AS dev
RUN apt-get update && apt-get install -y --no-install-recommends jq curl \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
# The push check (the sandbox block in repos.yaml) runs go vet, go test,
# golangci-lint and deslop in this image with no network, so the linters are
# installed here, where the build still has one. golangci-lint is the release
# binary, as CI installs it: v2.13.1 asks for Go 1.26 and this image carries
# Go 1.24. It is pinned to the version of ci.yml; deslop is unpinned on
# purpose, as in CI: take the new lints.
RUN arch=$(dpkg --print-architecture) \
 && curl -fsSL "https://github.com/golangci/golangci-lint/releases/download/v2.13.1/golangci-lint-2.13.1-linux-${arch}.tar.gz" \
    | tar -xz -C /usr/local/bin --strip-components=1 "golangci-lint-2.13.1-linux-${arch}/golangci-lint" \
 && GOBIN=/usr/local/bin go install github.com/vasilvestre/deslop-please-go/cmd/deslop-please@latest
ENV GOFLAGS=-mod=mod GOPROXY=off GOCACHE=/work/.gocache GOTMPDIR=/work/.gotmp TMPDIR=/work/.gotmp GOLANGCI_LINT_CACHE=/work/.golangci-lint CGO_ENABLED=0

FROM debian:stable-slim

ARG TARGETARCH=amd64
# 0 = skip tower, 1 = include it. The version and its checksums live in deploy/versions.env.
ARG WITH_TOWER=0

ENV DEBIAN_FRONTEND=noninteractive \
    HOME=/home/agent \
    PATH=/opt/agent/bin:/home/agent/.opencode/bin:$PATH

RUN apt-get update && apt-get install -y --no-install-recommends \
      bash ca-certificates curl git jq nodejs npm ripgrep tini unzip \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /opt/agent/bin && useradd -m -u 1000 agent

# awf
COPY --from=awf-build /go/bin/awf /opt/agent/bin/awf

# gh: no apt repo, just the release tarball
RUN set -eux; \
    case "${TARGETARCH}" in amd64) GHARCH=amd64 ;; arm64) GHARCH=arm64 ;; esac; \
    GHVER=$(curl -fsSL https://api.github.com/repos/cli/cli/releases/latest | jq -r .tag_name | sed 's/^v//'); \
    curl -fsSL -o /tmp/gh.tgz "https://github.com/cli/cli/releases/download/v${GHVER}/gh_${GHVER}_linux_${GHARCH}.tar.gz"; \
    tar -xzf /tmp/gh.tgz -C /tmp; \
    mv /tmp/gh_${GHVER}_linux_${GHARCH}/bin/gh /opt/agent/bin/gh

# tower: opt-in, prebuilt linux tarball. It carries the binary and its extensions,
# and a daemon that spins at 100% CPU once fixed the idle watcher (v0.1.1).
# The pin and one checksum per architecture come from deploy/versions.env; a tarball that
# does not match its checksum fails the build instead of being installed.
COPY deploy/versions.env /tmp/versions.env
RUN set -eux; \
    if [ "${WITH_TOWER}" = "1" ]; then \
      . /tmp/versions.env; \
      case "${TARGETARCH}" in \
        amd64) TARCH=x86_64-unknown-linux-gnu; TSHA=${TOWER_SHA256_X86_64} ;; \
        arm64) TARCH=aarch64-unknown-linux-gnu; TSHA=${TOWER_SHA256_AARCH64} ;; \
        *) echo "no tower tarball for ${TARGETARCH}" >&2; exit 1 ;; \
      esac; \
      curl -fsSL -o /tmp/tower.tgz "https://github.com/awf-project/tower/releases/download/${TOWER_VERSION}/tower-${TOWER_VERSION}-${TARCH}.tar.gz"; \
      echo "${TSHA}  /tmp/tower.tgz" | sha256sum -c -; \
      mkdir -p /opt/tower; \
      tar -xzf /tmp/tower.tgz -C /opt/tower; \
      install -m 755 /opt/tower/tower /opt/agent/bin/tower; \
    fi

# Read by tower as its extension search dir, next to ~/.local/share/tower/extensions.
ENV TOWER_EXTENSIONS_DIR=/opt/tower/extensions

# awf-gh: built on the host by `make build`, copied here
COPY bin/ /opt/agent/bin/
RUN chmod +x /opt/agent/bin/*

# repos: after the COPY above, so a host-built bin/repos never replaces the image's own.
COPY --from=repos-build /out/repos /opt/agent/bin/repos
COPY --from=repos-build /out/dots /opt/agent/bin/dots
ENV REPOS_BIN=/opt/agent/bin/repos

# Pre-create every bind-mount target: Docker creates missing parents as root,
# and then the agent cannot write next to them.
RUN mkdir -p /home/agent/.local/share/opencode /home/agent/.local/state \
             /home/agent/.config/gh /home/agent/.config/opencode /home/agent/.claude /state \
    && chown -R agent:agent /home/agent /state

USER agent
WORKDIR /home/agent

# The official installer writes to ~/.opencode/bin, which stays in the image.
RUN curl -fsSL https://opencode.ai/install | bash

# npm global installs land under $HOME/.npm-global (no root needed).
ENV NPM_CONFIG_PREFIX=/home/agent/.npm-global \
    PATH=/home/agent/.npm-global/bin:/opt/agent/bin:/home/agent/.opencode/bin:$PATH
RUN npm install -g @anthropic-ai/claude-code

ENTRYPOINT ["/usr/bin/tini", "--"]
CMD ["bash"]
