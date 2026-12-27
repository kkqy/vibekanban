FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/vibekanban .

FROM node:24-bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates git openssh-client \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
ENV HOME=/app/data/home \
    NPM_CONFIG_PREFIX=/app/data/cli \
    PATH=/app/data/cli/bin:$PATH
COPY --from=build /out/vibekanban /usr/local/bin/vibekanban
COPY --chmod=755 docker-entrypoint.sh /usr/local/bin/vk-entrypoint
RUN mkdir -p /app/data /app/projects && chown node:node /app/data /app/projects
USER node
ENTRYPOINT ["/usr/local/bin/vk-entrypoint"]
CMD ["/usr/local/bin/vibekanban"]
