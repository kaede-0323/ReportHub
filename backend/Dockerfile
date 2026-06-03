FROM golang:alpine AS builder
WORKDIR /build
ENV GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o server ./cmd/server

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /build/server .
COPY --from=builder /build/db/migrations ./db/migrations
EXPOSE 8080
CMD ["./server"]
