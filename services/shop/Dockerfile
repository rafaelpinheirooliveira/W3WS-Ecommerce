# --- fase 1: compilar ---
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/shop .

# --- fase 2: imagem final mínima, utilizador sem privilégios ---
FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /out/shop /usr/local/bin/shop
USER app
ENV SHOP_PORT=8082
EXPOSE 8082
HEALTHCHECK --interval=10s --timeout=3s --retries=5 \
  CMD wget -qO- http://127.0.0.1:${SHOP_PORT}/health || exit 1
ENTRYPOINT ["/usr/local/bin/shop"]
