# Built from the repository root: docker build -f services/gateway/Dockerfile .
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
COPY services/gateway/ ./services/gateway/

WORKDIR /src/services/gateway
RUN CGO_ENABLED=0 go build -trimpath -o /out/app ./cmd/gateway

FROM alpine:3.25

RUN apk add --no-cache ca-certificates && adduser -D -H -u 10001 app

WORKDIR /app
USER 10001
COPY --from=builder /out/ ./

CMD ["./app"]
