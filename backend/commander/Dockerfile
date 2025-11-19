FROM golang:1.23-alpine AS build
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o commander ./cmd/commander

FROM alpine:3.18
WORKDIR /app
COPY --from=build /app/commander .
CMD ["./commander"]
