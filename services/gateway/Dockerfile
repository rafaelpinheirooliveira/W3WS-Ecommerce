# --- fase 1: compilar ---
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway .

# --- fase 2: imagem final mínima, utilizador sem privilégios ---
FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /out/gateway /usr/local/bin/gateway
USER app
ENV GATEWAY_PORT=8080
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --retries=5 \
  CMD wget -qO- http://127.0.0.1:${GATEWAY_PORT}/health || exit 1
ENTRYPOINT ["/usr/local/bin/gateway"]
