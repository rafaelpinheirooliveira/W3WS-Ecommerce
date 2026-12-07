# --- fase 1: compilar ---
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/reputation .

# --- fase 2: imagem final mínima, utilizador sem privilégios ---
FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /out/reputation /usr/local/bin/reputation
USER app
ENV REPUTATION_PORT=8084
EXPOSE 8084
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=6 \
  CMD wget -qO- http://127.0.0.1:${REPUTATION_PORT}/health || exit 1
ENTRYPOINT ["/usr/local/bin/reputation"]
