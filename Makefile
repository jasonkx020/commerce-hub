# commerce-hub
#
# 常用目标：
#   make run          本地开发运行
#   make test         跑测试
#   make build        编译到 dist/（web 已嵌入二进制）
#   make dist         同 build，产出可部署的单一可执行文件
#   make dist-linux   交叉编译 Linux amd64
#   make dist-windows 交叉编译 Windows amd64
#   make clean        清理 dist/
#
# 可选变量：
#   GOOS / GOARCH     覆盖目标平台
#   BIN               输出文件名（默认按平台）
#
# Windows 可用 mingw32-make（或 Git Bash 的 make）。

APP  := commerce-hub
CMD  := ./cmd/server
DIST := dist

GOOS   ?= $(shell go env GOOS)
GOARCH ?= $(shell go env GOARCH)

# 通过 make 导出到子进程，避免 Unix 式「VAR=val cmd」在 cmd.exe 下失败
export GOOS
export GOARCH

ifeq ($(GOOS),windows)
  BIN ?= $(APP).exe
else
  BIN ?= $(APP)
endif

ifeq ($(OS),Windows_NT)
  MKDIR_DIST   = if not exist "$(DIST)" mkdir "$(DIST)"
  RM_DIST      = if exist "$(DIST)" rmdir /S /Q "$(DIST)"
  COPY_EXAMPLE = copy /Y .env.example "$(DIST)\.env.example"
else
  MKDIR_DIST   = mkdir -p $(DIST)
  RM_DIST      = rm -rf $(DIST)
  COPY_EXAMPLE = cp -f .env.example $(DIST)/.env.example
endif

.PHONY: all run test build dist dist-linux dist-windows clean help

all: dist

help:
	@echo "Targets:"
	@echo "  make run           go run ./cmd/server"
	@echo "  make test          go test ./..."
	@echo "  make build         build binary into $(DIST)/ (web embedded)"
	@echo "  make dist          same as build (single deployable binary)"
	@echo "  make dist-linux    cross-build linux/amd64"
	@echo "  make dist-windows  cross-build windows/amd64"
	@echo "  make clean         remove $(DIST)/"

run:
	go run $(CMD)

test:
	go test ./...

build:
	@$(MKDIR_DIST)
	go build -trimpath -ldflags="-s -w" -o $(DIST)/$(BIN) $(CMD)
	@$(COPY_EXAMPLE)
	@echo "built $(DIST)/$(BIN) ($(GOOS)/$(GOARCH), web embedded)"

dist: build
	@echo "ready: $(DIST)/$(BIN) + $(DIST)/.env.example"

dist-linux:
	@$(MAKE) dist GOOS=linux GOARCH=amd64 BIN=$(APP)

dist-windows:
	@$(MAKE) dist GOOS=windows GOARCH=amd64 BIN=$(APP).exe

clean:
	@$(RM_DIST)
	@echo "cleaned $(DIST)/"
