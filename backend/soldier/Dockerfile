FROM golang:1.23-alpine AS build
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o soldier ./cmd/soldier

FROM alpine:3.18
WORKDIR /app
COPY --from=build /app/soldier .
CMD ["./soldier"]
