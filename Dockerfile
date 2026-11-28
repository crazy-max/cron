# syntax=docker/dockerfile:1

# renovate: datasource=docker depName=golang versioning=docker
ARG GO_VERSION=1.27
# renovate: datasource=github-releases depName=golangci/golangci-lint
ARG GOLANGCI_LINT_VERSION=v2.15.0
# renovate: datasource=go depName=github.com/crazy-max/gopls-analyzers
ARG GOPLS_ANALYZERS_VERSION=v0.3.0

FROM golang:${GO_VERSION}-alpine AS base
RUN apk add --no-cache gcc git linux-headers musl-dev
WORKDIR /src

FROM base AS golangci-build
ARG GOLANGCI_LINT_VERSION
ADD https://github.com/golangci/golangci-lint.git#${GOLANGCI_LINT_VERSION} .
RUN --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache \
  go build -o /out/golangci-lint ./cmd/golangci-lint

FROM base AS lint
RUN --mount=type=bind,target=. \
  --mount=type=cache,target=/root/.cache,id=lint-cache \
  --mount=from=golangci-build,source=/out/golangci-lint,target=/usr/bin/golangci-lint \
  golangci-lint run ./...

FROM base AS gopls-analyzers
ARG GOPLS_ANALYZERS_VERSION
RUN --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache \
  GOTOOLCHAIN=auto GOBIN=/out go install github.com/crazy-max/gopls-analyzers/cmd/gopls-analyzers@${GOPLS_ANALYZERS_VERSION}

FROM base AS gopls-analyze
RUN --mount=type=bind,target=. \
  --mount=type=cache,target=/root/.cache,id=gopls-cache \
  --mount=from=gopls-analyzers,source=/out/gopls-analyzers,target=/usr/bin/gopls-analyzers \
  gopls-analyzers -list-analyzers && \
  go vet -vettool=/usr/bin/gopls-analyzers -exclude-generated ./...

FROM base AS test
RUN --mount=type=bind,target=. \
  --mount=type=cache,target=/root/.cache \
  go test -v -coverprofile=/tmp/coverage.txt -covermode=atomic -race ./... && \
  go tool cover -func=/tmp/coverage.txt

FROM scratch AS test-coverage
COPY --from=test /tmp/coverage.txt /coverage.txt
