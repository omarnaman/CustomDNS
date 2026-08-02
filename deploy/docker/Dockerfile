FROM golang:1.25-alpine AS builder
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/custom-dns-server ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/custom-dns-server /usr/local/bin/custom-dns-server
COPY configs/server.yaml /etc/custom-dns/server.yaml
EXPOSE 8080
ENTRYPOINT ["custom-dns-server", "-config", "/etc/custom-dns/server.yaml"]
