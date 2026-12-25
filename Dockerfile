FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=0.0.0
ARG COMMIT=none
RUN test "$TARGETOS" = linux && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=$VERSION -X main.commit=$COMMIT" -o /tv-controller ./cmd/tv-controller

FROM debian:bookworm-slim
# Monitor mode needs CAP_NET_ADMIN, which a non-root user only gets from a file
# capability. That binary cannot start unless the container has the capability,
# so use a copy and keep the plain cec-ctl for commands.
RUN apt-get update \
    && apt-get install -y --no-install-recommends v4l-utils libcap2-bin \
    && cp /usr/bin/cec-ctl /usr/local/bin/cec-ctl-monitor \
    && setcap cap_net_admin+ep /usr/local/bin/cec-ctl-monitor \
    && apt-get purge -y --auto-remove libcap2-bin \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /tv-controller /usr/local/bin/tv-controller
ENV TV_CEC_MONITOR_COMMAND=/usr/local/bin/cec-ctl-monitor
USER 10001:10001
EXPOSE 8088
ENTRYPOINT ["/usr/local/bin/tv-controller"]
