FROM golang:1.27.4-bookworm AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY services/ ./services/
COPY web/ ./web/

ARG SERVICE

RUN CGO_ENABLED=0 go build \
    -o /out/service ./cmd/${SERVICE}


FROM debian:bookworm-slim

WORKDIR /app

COPY --from=builder /out/service /app/service

ENTRYPOINT ["/app/service"]
