# Built from the repository root: docker build -f services/auth/Dockerfile .
# The generated protos (common/protos/gen-go) are not in git: make generate-proto first.
FROM golang:1.27.5-alpine AS builder

WORKDIR /src

# Every module of go.work, so the dependencies download in a layer of their own.
COPY go.work go.work.sum ./
COPY common/utils/go.mod common/utils/go.sum ./common/utils/
COPY common/protos/go.mod common/protos/go.sum ./common/protos/
COPY common/trust/go.mod common/trust/go.sum ./common/trust/
COPY services/auth/go.mod services/auth/go.sum ./services/auth/
COPY services/demo/go.mod services/demo/go.sum ./services/demo/
COPY services/gateway/go.mod services/gateway/go.sum ./services/gateway/
COPY services/hub/go.mod services/hub/go.sum ./services/hub/
COPY owner/go.mod owner/go.sum ./owner/
COPY station-node/go.mod station-node/go.sum ./station-node/
RUN go mod download

COPY common/ ./common/
COPY services/auth/ ./services/auth/

WORKDIR /src/services/auth
RUN CGO_ENABLED=0 go build -trimpath -o /out/app ./cmd/auth \
 && CGO_ENABLED=0 go build -trimpath -o /out/migrator ./cmd/migrator \
 && CGO_ENABLED=0 go build -trimpath -o /out/invite ./cmd/invite

FROM alpine:3.21

RUN apk add --no-cache ca-certificates && adduser -D -H -u 10001 app

WORKDIR /app
USER 10001
COPY --from=builder /out/ ./
COPY services/auth/migrations ./migrations
COPY services/auth/entrypoint.sh /entrypoint.sh

# The migrations run before the server (and seal the emails left in the clear).
ENTRYPOINT ["/entrypoint.sh"]
