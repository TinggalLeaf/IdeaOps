# 1) 前端静态导出
FROM node:22-alpine AS web-build
WORKDIR /src/ideaops-web
RUN npm install -g pnpm@12.8.1
COPY ideaops-web/package.json ideaops-web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY ideaops-web/ ./
RUN pnpm build:static

# 2) 把前端产物放进 go:embed 目录后编译 Go，前端被打进同一个二进制
FROM golang:alpine AS go-build
# 默认使用与本地一致的模块代理，可通过 compose 的 GOPROXY 构建参数覆盖。
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=$GOPROXY
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY server ./server
COPY --from=web-build /src/ideaops-web/out/ ./server/web/dist/
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/ideaops ./server

# 3) 只包含一个二进制的运行镜像
FROM alpine:3.20
COPY --from=go-build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
RUN adduser -D -H -u 10001 ideaops
WORKDIR /app
COPY --from=go-build /out/ideaops /app/ideaops
RUN mkdir -p /app/data && chown -R ideaops:ideaops /app
USER ideaops
ENV PORT=8080 IDEAOPS_DB=/app/data/ideaops.db IDEAOPS_UPLOAD_DIR=/app/data/uploads
EXPOSE 8080
CMD ["/app/ideaops"]
