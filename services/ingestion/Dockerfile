# --- build ---
FROM golang:1.23-alpine AS build
WORKDIR /src
# go.mod e go.sum primeiro: a camada de dependências fica em cache enquanto não mudarem
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ingestion .

# --- runtime ---
FROM alpine:3.20
# utilizador sem privilégios: o serviço só precisa de ler os ficheiros e abrir uma porta
RUN adduser -D -u 10001 app
USER app
COPY --from=build /out/ingestion /usr/local/bin/ingestion
ENV PORT=8081 DATA_DIR=/data GIN_MODE=release
EXPOSE 8081
HEALTHCHECK --interval=15s --timeout=3s --retries=3 \
  CMD wget -qO- http://localhost:${PORT}/health || exit 1
ENTRYPOINT ["ingestion"]
