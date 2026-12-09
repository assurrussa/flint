# syntax=docker/dockerfile:1
FROM node:24-alpine AS frontend

WORKDIR /build/ui
COPY ui/package.json ui/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY ui/ ./
RUN npm run build

WORKDIR /build/starter
COPY examples/starter/web/package.json examples/starter/web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY examples/starter/web/ ./
RUN npm run build

FROM golang:1.27.4-alpine AS build
WORKDIR /modules
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

ARG FLINT_SOURCE_REVISION
ARG FLINT_SOURCE_BRANCH
ARG FLINT_STARTER_VIDEO=false
WORKDIR /src
RUN --mount=type=bind,source=.,target=/src \
    mkdir -p /out/bin \
    && sh examples/starter/source-revision.sh "$FLINT_SOURCE_REVISION" /out/source-branch "$FLINT_SOURCE_BRANCH" > /out/revision \
    && printf 'Flint source revision %s\n' "$(cat /out/revision)"
RUN --mount=type=bind,source=.,target=/src \
    --mount=type=bind,from=frontend,source=/build/ui/dist,target=/src/ui/dist \
    --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    revision=$(cat /out/revision) \
    && branch=$(base64 < /out/source-branch | tr -d '\n') \
    && buildversion=github.com/assurrussa/flint/internal/buildversion \
    && export CGO_ENABLED=0 GOWORK=off \
    && flags="-X $buildversion.sourceRevision=$revision -X $buildversion.sourceBranchBase64=$branch" \
    && go build -buildvcs=false -mod=readonly -trimpath -ldflags "$flags" -o /out/bin/flint-starter ./examples/starter \
    && case "$FLINT_STARTER_VIDEO" in \
        false) ;; \
        true) go -C examples/starter-video build -buildvcs=false -mod=readonly -trimpath -ldflags "$flags" \
            -o /out/bin/flint-starter-video . ;; \
        *) printf '%s\n' 'FLINT_STARTER_VIDEO must be true or false' >&2; exit 2 ;; \
    esac

FROM alpine:3.24
RUN addgroup -S flint && adduser -S -G flint flint \
    && mkdir -p /app/storage/app/private/demo-message-media /app/storage/app/private/demo-product-photos \
        /app/storage/app/private/demo-product-videos /app/storage/app/video-spool \
    && chmod 700 /app/storage/app/private/demo-product-videos /app/storage/app/video-spool \
    && chown -R flint:flint /app/storage
WORKDIR /app
COPY --from=build /out/bin/ /usr/local/bin/
COPY --from=build /out/revision /app/revision
COPY --from=frontend /build/starter/dist /app/web/dist
COPY examples/starter/docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
USER flint
EXPOSE 8080
ENTRYPOINT ["/bin/sh", "/usr/local/bin/docker-entrypoint.sh"]
CMD ["serve"]
