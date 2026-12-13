FROM golang:1.23.5-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go test -mod=mod ./...
RUN CGO_ENABLED=0 go build -mod=mod -o /concession .
FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=builder /concession /concession
EXPOSE 8091
ENTRYPOINT ["/concession"]
