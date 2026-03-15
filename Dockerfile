# Build stage
FROM golang:1.25.1 AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=1 go build -ldflags="-w -s" -o /usr/local/bin/crypto-pilot ./cmd/crypto-pilot

# Runtime stage
FROM debian:bookworm-slim

RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates tzdata && \
    rm -rf /var/lib/apt/lists/* && \
    useradd -m -u 1000 crypto

COPY --from=builder /usr/local/bin/crypto-pilot /usr/local/bin/crypto-pilot

USER crypto
WORKDIR /home/crypto

CMD ["crypto-pilot", "serve"]
