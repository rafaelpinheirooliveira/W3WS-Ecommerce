# Servidor SPARQL Apache Jena Fuseki, descarregado do Maven Central com
# verificação do checksum SHA-1 (o método descrito na documentação da Apache).
FROM eclipse-temurin:21-jre-alpine AS download
ARG JENA_VERSION=6.3.0
RUN apk add --no-cache wget ca-certificates
WORKDIR /dl
RUN set -eux; \
    base="https://repo1.maven.org/maven2/org/apache/jena/jena-fuseki-server/${JENA_VERSION}"; \
    wget -q -O fuseki.jar "${base}/jena-fuseki-server-${JENA_VERSION}.jar"; \
    echo "$(wget -q -O - ${base}/jena-fuseki-server-${JENA_VERSION}.jar.sha1)  fuseki.jar" | sha1sum -c -

FROM eclipse-temurin:21-jre-alpine
RUN adduser -D -u 10001 fuseki && mkdir -p /fuseki/databases/DB && chown -R fuseki /fuseki
COPY --from=download /dl/fuseki.jar /fuseki/fuseki.jar
USER fuseki
WORKDIR /fuseki
ENV JAVA_OPTIONS="-Xmx512m"
EXPOSE 3030
# ASK {} é a consulta mais barata possível: prova que o endpoint SPARQL responde.
HEALTHCHECK --interval=10s --timeout=5s --start-period=20s --retries=6 \
  CMD wget -qO- "http://127.0.0.1:3030/ds/sparql?query=ASK%7B%7D" || exit 1
# TDB2 persistente no volume; --update permite escrita (por isso nunca se publica a porta).
ENTRYPOINT ["sh", "-c", "mkdir -p /fuseki/databases/DB && exec java $JAVA_OPTIONS -jar /fuseki/fuseki.jar --tdb2 --loc=/fuseki/databases/DB --update /ds"]