# ==================== 前端构建（唯一版本源 server/version/VERSION）====================
# 构建上下文必须是项目根：docker compose 用 context: . / dockerfile: server/Dockerfile
FROM node:22-alpine AS web-builder

WORKDIR /build
COPY web/package.json web/package-lock.json ./web/
COPY server/version/VERSION ./server/version/VERSION

WORKDIR /build/web
RUN npm ci
# 防止绕过 CI 直接构建出版本漂移的镜像
RUN test "$(tr -d ' \t\r\n' < ../server/version/VERSION)" = "$(node -p 'require("./package.json").version')" \
    || (echo "版本不一致：server/version/VERSION 与 web/package.json 不同步" >&2; exit 1)
COPY web/ ./
RUN npm run build   # 产出 /build/dist（vite outDir: ../dist）

# ==================== Go 后端构建（内嵌前端 + VERSION）====================
FROM golang:1.26.12-alpine AS builder

RUN apk add --no-cache git ca-certificates
WORKDIR /build/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
# //go:embed all:dist 要求前端产物位于 server/dist
COPY --from=web-builder /build/dist ./dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/nvs-server .

# ==================== 运行阶段 ====================
FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai
WORKDIR /app

COPY --from=builder /out/nvs-server ./nvs-server
RUN mkdir -p /app/data /data/novels /data/uploads

EXPOSE 8080
CMD ["./nvs-server"]
