ARG BASE_IMAGE_REGISTRY=docker.m.daocloud.io

FROM ${BASE_IMAGE_REGISTRY}/library/node:22-bookworm-slim AS web
WORKDIR /src
ARG NPM_REGISTRY=https://registry.npmmirror.com
COPY package.json package-lock.json ./
RUN npm ci --registry="$NPM_REGISTRY"
COPY index.html tsconfig.json vite.config.ts ./
COPY src ./src
RUN npm run build

FROM ${BASE_IMAGE_REGISTRY}/library/golang:1.25-bookworm AS backend
WORKDIR /src
ARG YUCHAO_GOPROXY=https://goproxy.cn|https://proxy.golang.org|direct
ENV GOPROXY=$YUCHAO_GOPROXY CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN go test ./... && go build -trimpath -ldflags="-s -w" -o /yuchao .

FROM ${BASE_IMAGE_REGISTRY}/library/debian:bookworm-slim
WORKDIR /app
COPY --from=backend /yuchao /app/yuchao
COPY --from=web /src/dist /app/dist
RUN install -d -m 0750 -o 10001 -g 10001 /data
USER 10001:10001
ENV YUCHAO_ADDR=:8080 YUCHAO_DB=/data/yuchao.sqlite YUCHAO_WEB=/app/dist
EXPOSE 8080
ENTRYPOINT ["/app/yuchao"]
