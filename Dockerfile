FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/bron ./cmd/app

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata && adduser -D -H -u 10001 bron

WORKDIR /app

COPY --from=builder /out/bron /app/bron
COPY bron.toml /app/bron.toml

ENV BRON_CONFIG=/app/bron.toml

USER bron

EXPOSE 4489

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 CMD wget -qO- http://127.0.0.1:4489/healthz || exit 1

ENTRYPOINT ["/app/bron"]
