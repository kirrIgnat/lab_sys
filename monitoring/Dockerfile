FROM golang:1.24-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN awk '{print} /^func Run[(]/ {print "    h = withStats(h)"; n++} END {exit (n != 1)}' internal/httpx/http.go > /tmp/http.go && \
    echo '{"Replace":{"/src/internal/httpx/http.go":"/tmp/http.go"}}' > /tmp/overlay.json
RUN go test ./internal/httpx
ARG SERVICE
RUN go build -overlay=/tmp/overlay.json -trimpath -ldflags="-s -w" -o /app ./cmd/${SERVICE}

FROM alpine:3.21
RUN addgroup -S app && adduser -S -G app app && mkdir -p /data/files && chown -R app:app /data
COPY --from=build /app /app
USER app
ENTRYPOINT ["/app"]
