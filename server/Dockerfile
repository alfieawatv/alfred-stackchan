# syntax=docker/dockerfile:1.7
# Alfred StackChan Voice Server (Raspberry Pi 5 linux/arm64 & linux/amd64)
# Built on pinned rudyll/stackchan-ai-server + Alfred persona, memory, live HA context & proactive desk-arrival engine.

FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git gcc musl-dev opus-dev opusfile-dev pkgconf patch

WORKDIR /src
ARG UPSTREAM_COMMIT=195eed0f41a039762998fc58315efc1077447cb5
RUN git init -q . && \
    git remote add origin https://github.com/rudyll/stackchan-ai-server.git && \
    git fetch -q --depth 1 origin ${UPSTREAM_COMMIT} && \
    git checkout -q FETCH_HEAD

COPY patches/alfred-core.patch /tmp/alfred-core.patch
RUN sed -i 's/\r$//' /tmp/alfred-core.patch && \
    patch -p1 < /tmp/alfred-core.patch

COPY src/*.go /src/stackchan-server/server/internal/service/ai/

WORKDIR /src/stackchan-server/server
RUN CGO_ENABLED=1 go test ./internal/service/ai/ && \
    CGO_ENABLED=1 go build -o /out/stackchan-server .

FROM alpine:3.20

RUN apk add --no-cache opus opusfile bash ca-certificates tzdata jq

WORKDIR /app
COPY --from=builder /out/stackchan-server /app/stackchan-server
COPY run.sh /run.sh
RUN sed -i 's/\r$//' /run.sh && chmod +x /run.sh

VOLUME ["/data"]
EXPOSE 12800
CMD ["/run.sh"]
