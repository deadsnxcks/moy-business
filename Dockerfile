# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM alpine:3.22

RUN adduser -D -u 10001 app

WORKDIR /app

COPY --from=build /out/api /app/api

RUN mkdir -p /data/files && chown -R app:app /app /data/files

USER app

EXPOSE 8080

ENTRYPOINT ["/app/api"]
