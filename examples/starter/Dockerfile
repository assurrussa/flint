# syntax=docker/dockerfile:1
FROM node:24-alpine AS frontend

WORKDIR /build/ui
COPY ui/package.json ui/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY ui/ ./
RUN npx --no-install vite build --mode react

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
WORKDIR /src
RUN --mount=type=bind,source=.,target=/src \
    --mount=type=bind,from=frontend,source=/build/ui/dist/react,target=/src/ui/dist/react \
    --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOWORK=off go build -buildvcs=false -mod=readonly -trimpath -o /out/flint-starter ./examples/starter
RUN --mount=type=bind,source=.,target=/src \
    sh examples/starter/source-revision.sh "$FLINT_SOURCE_REVISION" > /out/revision \
    && printf 'Flint source revision %s\n' "$(cat /out/revision)"

FROM alpine:3.24
RUN addgroup -S flint && adduser -S -G flint flint && mkdir -p /app/storage && chown flint:flint /app/storage
WORKDIR /app
COPY --from=build /out/flint-starter /usr/local/bin/flint-starter
COPY --from=build /out/revision /app/revision
COPY --from=frontend /build/starter/dist /app/web/dist
COPY examples/starter/docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
USER flint
EXPOSE 8080
ENTRYPOINT ["/bin/sh", "/usr/local/bin/docker-entrypoint.sh"]
CMD ["serve"]
