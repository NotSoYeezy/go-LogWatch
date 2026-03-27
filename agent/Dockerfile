FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /logwatch-agent ./cmd/agent

FROM alpine:3.19
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /logwatch-agent .
ENTRYPOINT ["./logwatch-agent"]
CMD ["--config", "/etc/logwatch-agent/config.yaml"]
