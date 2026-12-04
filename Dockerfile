# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build

RUN apk add --no-cache ca-certificates git

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations

ARG SERVICE
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/service "./cmd/${SERVICE}"

FROM alpine:3.21 AS runtime

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 65532 app \
    && adduser -S -D -H -u 65532 -G app app

WORKDIR /app
COPY --from=build /out/service /app/service

USER 65532:65532
ENTRYPOINT ["/app/service"]
EXPOSE 8080

FROM runtime AS api
ARG TARGETARCH

FROM runtime AS worker
ARG TARGETARCH

FROM runtime AS admin
ARG TARGETARCH
