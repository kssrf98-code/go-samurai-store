# ビルドステージ
FROM golang:1.27-alpine AS builder
LABEL stage=builder

RUN apk update && apk add --no-cache git ca-certificates tzdata && update-ca-certificates
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/server ./cmd/server/main.go

# 実行ステージ
FROM alpine:latest
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo
ENV TZ=Asia/Tokyo
WORKDIR /app
COPY --from=builder /app/server /app/server
COPY --from=builder /app/db /app/db
COPY --from=builder /app/uploads /app/uploads
EXPOSE 8080
CMD ["/app/server"]
