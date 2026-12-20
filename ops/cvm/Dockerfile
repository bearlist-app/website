# Build on the CVM with the builder's default network. Only the running
# website joins npm_default, via compose.yaml. No production secrets here.
# DDN mirror, linux/amd64. Pin the actual manifests rather than mutable tags.
ARG NODE_IMAGE=swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/library/node:24-alpine@sha256:2c05a7dca5128127ca4b7d3c86ccc3a22ad2f7e11b338f190db74acd784222f3
ARG GO_IMAGE=swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/library/golang:1.27.5-alpine3.25@sha256:88856594b5002fa185a80ea87b1a608e527531e033022ad6458aaa7b342d457a
FROM ${NODE_IMAGE} AS web
WORKDIR /work
ENV NODE_OPTIONS=--max-old-space-size=1024
COPY package.json package-lock.json .npmrc ./
RUN --mount=type=cache,id=bearlist-site-npm,target=/root/.npm npm ci
COPY tsconfig.json vite.config.mjs ./
COPY web/ web/
COPY static/ static/
RUN npm run build

FROM ${GO_IMAGE} AS build
WORKDIR /work
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GOMAXPROCS=2 GOMEMLIMIT=1200MiB \
    GOPROXY=https://goproxy.cn GONOPROXY=none \
    GOSUMDB="sum.golang.org https://goproxy.cn/sumdb/sum.golang.org"
COPY go.mod go.sum ./
COPY cmd/site/ cmd/site/
COPY internal/ internal/
COPY --from=web /work/cmd/site/dist/ cmd/site/dist/
RUN --mount=type=cache,id=bearlist-site-mod,target=/go/pkg/mod \
    --mount=type=cache,id=bearlist-site-go,target=/root/.cache/go-build \
    go build -mod=readonly -trimpath -ldflags="-s -w" -o /site ./cmd/site && \
    test -s /etc/ssl/certs/ca-certificates.crt

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /site /site
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/site"]
