# 项目名称
APP_NAME := shiit_collector
# 输出目录
BUILD_DIR := build
# 配置文件
CONFIG_SRC := config/config.yaml
CONFIG_DST := $(BUILD_DIR)/config.yaml
# Go 参数
GOFLAGS := -trimpath
LDFLAGS := -s -w

# 默认目标
.PHONY: all
all: build

# 复制配置文件
.PHONY: copy-config
copy-config:
	@mkdir -p $(BUILD_DIR)
	@cp $(CONFIG_SRC) $(CONFIG_DST)
	@echo "Copied: $(CONFIG_DST)"

# 本地编译
.PHONY: build
build:
	go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(APP_NAME) .

# 清理
.PHONY: clean
clean:
	rm -rf $(BUILD_DIR) $(APP_NAME)

# 依赖管理
.PHONY: deps
deps:
	go mod tidy
	go mod download

# 运行
.PHONY: run
run: build
	./$(APP_NAME)

# 跨平台编译 - 全部
.PHONY: build-all
build-all: copy-config build-linux build-darwin build-windows

# Linux 编译
.PHONY: build-linux
build-linux: copy-config build-linux-amd64 build-linux-arm64

.PHONY: build-linux-amd64
build-linux-amd64:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 GOOS=linux GOARCH=amd64 CC=x86_64-linux-musl-gcc \
		go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME)-linux-amd64 .
	@echo "Built: $(BUILD_DIR)/$(APP_NAME)-linux-amd64"

.PHONY: build-linux-arm64
build-linux-arm64:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 GOOS=linux GOARCH=arm64 CC=aarch64-linux-musl-gcc \
		go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME)-linux-arm64 .
	@echo "Built: $(BUILD_DIR)/$(APP_NAME)-linux-arm64"

# macOS 编译
.PHONY: build-darwin
build-darwin: copy-config build-darwin-amd64 build-darwin-arm64

.PHONY: build-darwin-amd64
build-darwin-amd64:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 \
		go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME)-darwin-amd64 .
	@echo "Built: $(BUILD_DIR)/$(APP_NAME)-darwin-amd64"

.PHONY: build-darwin-arm64
build-darwin-arm64:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 \
		go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME)-darwin-arm64 .
	@echo "Built: $(BUILD_DIR)/$(APP_NAME)-darwin-arm64"

# Windows 编译
.PHONY: build-windows
build-windows: copy-config build-windows-amd64

.PHONY: build-windows-amd64
build-windows-amd64:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc \
		go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME)-windows-amd64.exe .
	@echo "Built: $(BUILD_DIR)/$(APP_NAME)-windows-amd64.exe"

# 本地平台编译（自动检测）
.PHONY: build-local
build-local: copy-config
	@mkdir -p $(BUILD_DIR)
	go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME) .
	@echo "Built: $(BUILD_DIR)/$(APP_NAME)"

# 帮助信息
.PHONY: help
help:
	@echo "可用命令:"
	@echo "  make build            - 本地编译"
	@echo "  make run              - 编译并运行"
	@echo "  make clean            - 清理构建产物"
	@echo "  make deps             - 下载依赖"
	@echo ""
	@echo "跨平台编译:"
	@echo "  make build-all        - 编译所有平台"
	@echo "  make build-linux      - 编译 Linux (amd64 + arm64)"
	@echo "  make build-darwin     - 编译 macOS (amd64 + arm64)"
	@echo "  make build-windows    - 编译 Windows (amd64)"
	@echo ""
	@echo "单平台编译:"
	@echo "  make build-linux-amd64"
	@echo "  make build-linux-arm64"
	@echo "  make build-darwin-amd64"
	@echo "  make build-darwin-arm64"
	@echo "  make build-windows-amd64"
