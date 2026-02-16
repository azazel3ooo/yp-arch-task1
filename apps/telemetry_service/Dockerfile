FROM golang:1.22-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
RUN go mod tidy
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o telemetry-service .

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/telemetry-service .
EXPOSE 8082
CMD ["./telemetry-service"]
