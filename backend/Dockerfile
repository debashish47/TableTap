# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder
WORKDIR /src

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/tabletap-server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/tabletap-bootstrap ./cmd/bootstrap

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=builder /out/tabletap-server /app/tabletap-server
COPY --from=builder /out/tabletap-bootstrap /app/tabletap-bootstrap

EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/tabletap-server"]
