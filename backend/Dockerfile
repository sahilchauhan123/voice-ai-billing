FROM docker.io/library/golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod ./
RUN go mod download || true
COPY . .
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o /bolobhai-server ./cmd/server

FROM docker.io/library/alpine:3.20
RUN apk add --no-cache ca-certificates wget
WORKDIR /app
COPY --from=builder /bolobhai-server /app/bolobhai-server
EXPOSE 8080
CMD ["/app/bolobhai-server"]

