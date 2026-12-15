ARG VERSION=dev
ARG BUILD_TIME=unknown
ARG GIT_COMMIT=unknown
# 三个基础镜像都做成正本构建参数，默认值保持原行为不变（2026-12-13 发版踩坑）：
# 本机直连 registry-1.docker.io 会 TLS 超时，而 buildx 的容器构建器不读本机镜像与加速器配置，
# 只能把地址显式换成可达源，例如：
#   NODE_IMAGE=docker.m.daocloud.io/library/node:20-alpine \
#   GO_IMAGE=docker.m.daocloud.io/library/golang:1.26-alpine \
#   BASE_IMAGE=docker.m.daocloud.io/library/alpine:3.20 ./scripts/build-docker-multi.sh
ARG NODE_IMAGE=node:20-alpine
ARG GO_IMAGE=golang:1.26-alpine
ARG BASE_IMAGE=alpine:3.20

FROM ${NODE_IMAGE} AS frontend-builder
WORKDIR /app/web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM ${GO_IMAGE} AS backend-builder
ARG APK_MIRROR=""
ARG VERSION
ARG BUILD_TIME
ARG GIT_COMMIT
WORKDIR /app/server
COPY server/go.mod server/go.sum ./
# 模块代理同样做成构建参数：本机直连 proxy.golang.org 会 EOF（2026-12-13 实测），
# 容器构建器又拿不到宿主代理设置，只能显式换源。留空即 Go 默认行为。
ARG GOPROXY=""
RUN if [ -n "${GOPROXY}" ]; then go env -w GOPROXY="${GOPROXY}"; fi && go mod download
COPY server/ ./
# 输出名不能叫 collect：./collect 是业务包目录，-o collect . 会把二进制写进该目录，
# 导致最终层拷出去的是源码目录而非可执行文件。改用 server-bin，最终层重命名。
RUN if [ -n "${APK_MIRROR}" ]; then sed -i "s#https://dl-cdn.alpinelinux.org#${APK_MIRROR}#" /etc/apk/repositories; fi && \
	apk add --no-cache gcc musl-dev && \
	CGO_ENABLED=1 GOOS=linux go build \
	  -ldflags "-X smallgo/server/version.Version=${VERSION} -X smallgo/server/version.BuildTime=${BUILD_TIME} -X smallgo/server/version.GitCommit=${GIT_COMMIT} -X smallgo/server/version.AppName=collect" \
	  -o server-bin .

FROM ${BASE_IMAGE}
# apk 源可选覆盖（默认官方 CDN）：网络不通时传 APK_MIRROR=https://mirrors.tuna.tsinghua.edu.cn
ARG APK_MIRROR=""
RUN if [ -n "${APK_MIRROR}" ]; then sed -i "s#https://dl-cdn.alpinelinux.org#${APK_MIRROR}#" /etc/apk/repositories; fi && \
	apk add --no-cache ca-certificates tzdata
RUN adduser -D -u 1000 appuser
WORKDIR /app
COPY --from=backend-builder /app/server/server-bin ./collect
COPY --from=frontend-builder /app/web/dist ./static/dist
RUN mkdir -p /app/data && chown -R appuser:appuser /app
USER appuser
EXPOSE 8912
VOLUME ["/app/data"]
HEALTHCHECK --interval=30s --timeout=3s --retries=3 \
  CMD wget -qO- http://localhost:8912/api/version || exit 1
ENTRYPOINT ["./collect"]
CMD ["-data-dir", "/app/data", "-web-dir", "./static/dist"]
