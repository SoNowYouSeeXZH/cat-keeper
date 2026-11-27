# 两阶段构建：第一阶段用完整的 Go 镜像编译，第二阶段只放编译好的二进制。
# 最终镜像约 50MB，不带 Go 编译器和源码（只用一个阶段的话会有几百 MB）。

# ---------- 第一阶段：编译 ----------
FROM golang:1.27-alpine AS build
WORKDIR /src
# 国内拉依赖走 goproxy.cn；CGO_ENABLED=0 编译出不依赖系统 C 库的静态二进制
ENV GOPROXY=https://goproxy.cn,direct CGO_ENABLED=0
# 先只拷 go.mod / go.sum 下载依赖：依赖没变时这一层直接用缓存，只改代码时重新构建更快
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# -trimpath 去掉本机路径信息；-s -w 去掉调试符号，二进制更小
RUN go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# ---------- 第二阶段：运行 ----------
FROM alpine:3.22
# ca-certificates：以后如果改成用 https 调外部接口需要它；adduser：建一个普通用户，不用 root 运行服务
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 app
USER app
COPY --from=build /out/server /app/server
# 监听 8080 而不是 80：普通用户在很多环境里不能监听 1024 以下的端口。云托管「服务设置」里端口填 8080
ENV APP_ENV=prod PORT=8080
EXPOSE 8080
ENTRYPOINT ["/app/server"]
