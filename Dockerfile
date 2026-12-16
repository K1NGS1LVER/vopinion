FROM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN mkdir -p ../internal/web && npm run build

FROM golang:1.27.3-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/internal/web/static/app ./internal/web/static/app
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/vopinion ./cmd/vopinion

FROM alpine:3.23
RUN apk add --no-cache ca-certificates \
 && addgroup -S -g 10001 vopinion \
 && adduser -S -D -H -u 10001 -G vopinion -h /app vopinion \
 && mkdir -p /app/data /app/media/generated \
 && chown -R vopinion:vopinion /app
WORKDIR /app
COPY --from=build /out/vopinion /usr/local/bin/vopinion
USER vopinion
ENV OLLAMA_BASE_URL=http://localhost:11434
EXPOSE 8080
VOLUME ["/app/data", "/app/media/generated"]
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["vopinion"]
CMD ["serve", "--sim", "--local", "--addr", ":8080", "--db", "/app/data/vopinion.db", "--pid-file", "/app/data/vopinion.pid"]
