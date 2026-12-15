# Proto Generation Constants

LOCAL_BIN := $(CURDIR)/common/protos/bin
INSTALL_PROTOS_GEN_VALIDATE_VERSION := v1.2.1
# buf builds the protos with the imports buf.lock pins (googleapis, protoc-gen-validate) and runs
# the plugins of bin/: no protoc, no download of moving branches.
BUF := go run github.com/bufbuild/buf/cmd/buf@v1.76.0

# Proto Generation Variables

PROTO_DIR := common/protos/proto
GEN_DIR := common/protos/gen-go

# Proto Generation Commands

.PHONY: install-deps
install-deps:
	@echo "Installing protobuf generation tools..."
	@if [ ! -d "$(LOCAL_BIN)" ]; then \
		mkdir -p "$(LOCAL_BIN)"; \
	fi
	@echo "Installing protoc-gen-go..."
	@GOBIN="$(LOCAL_BIN)" go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.28.1
	@echo "Installing protoc-gen-go-grpc..."
	@GOBIN="$(LOCAL_BIN)" go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.2
	@echo "Installing protoc-gen-grpc-gateway..."
	@GOBIN="$(LOCAL_BIN)" go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway@v2.15.2
	@echo "Installing protoc-gen-validate..."
	@GOBIN="$(LOCAL_BIN)" go install github.com/envoyproxy/protoc-gen-validate@$(INSTALL_PROTOS_GEN_VALIDATE_VERSION)
	@echo "All protobuf tools installed successfully!"

.PHONY: generate-proto
generate-proto:
	@echo "Generating Go code from proto files..."
	@rm -rf "$(GEN_DIR)"
	@cd common/protos && $(BUF) generate
	@echo "Proto generation completed successfully!"

.PHONY: lint-proto
lint-proto:
	@cd common/protos && $(BUF) lint

.PHONY: clean
clean:
	@echo "Cleaning generated files..."
	@rm -rf "$(GEN_DIR)" "$(LOCAL_BIN)"
	@echo "Cleanup completed!"


# Go Workspace Management

WORKSPACE_MODULES := common/protos common/trust common/utils owner services/auth services/demo services/gateway services/hub station-node

.PHONY: sync-workspace
sync-workspace:
	@echo "Syncing Go workspace..."
	@go work sync
	@echo "Workspace synced!"

.PHONY: tidy-workspace
tidy-workspace:
	@echo "Tidying all modules in workspace..."
	@for m in $(WORKSPACE_MODULES); do \
		echo "  -> $$m"; \
		(cd "$$m" && go mod tidy); \
	done
	@echo "All modules tidied!"


# Development Commands

.PHONY: help
help:
	@echo ""
	@echo "PixelCloud - Available Commands:"
	@echo ""
	@echo "Setup & Dependencies:"
	@echo "  install-deps          - Install protobuf generation tools"
	@echo ""
	@echo "Code Generation:"
	@echo "  generate-proto        - Generate Go code from proto files (buf)"
	@echo "  lint-proto            - Lint the protos (buf)"
	@echo "  clean                 - Clean generated proto files"
	@echo ""
	@echo "Go Workspace:"
	@echo "  sync-workspace        - Sync Go workspace modules"
	@echo "  tidy-workspace        - Tidy all modules in workspace"
	@echo ""
