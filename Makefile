# NVS 前后端构建入口（双轨：默认国际轨 / 国密轨 gm）
# 用法：
#   make build            默认国际轨（零国密依赖）
#   make build-gm         纯 Go 国密轨（-tags gm，依赖 go.gm.mod）
#   make build-gitvcs     版本控制启用真实 git 仓库后端（-tags gitvcs，运行时 NVS_VCS_BACKEND=git）
#   make test / test-gm   对应轨的测试（test 走 nodist 轨，不要求先构建前端）
#   make test-embed       带真实 embed 产物的测试（需先 make dist）
#   make gm-audit         输出国密自检报告（Markdown）
#   make credential-age   凭据年龄报表
#   make scan-secrets     扫描前端产物中的疑似密钥
#   make dist             构建前端并同步到 server/dist（embed 源）
SHELL := /bin/bash
GO ?= go
# 唯一版本源：server/version/VERSION（Go embed + Vite define + CI/Release 全读这一个文件）
VERSION := $(shell tr -d ' \t\r\n' < server/version/VERSION)

.PHONY: build build-gitvcs build-gm build-gm-cgo test test-embed test-gitvcs test-gm dist dist-check hooks check check-all gm-audit credential-age scan-secrets tidy-gm clean version

build:
	cd server && CGO_ENABLED=0 $(GO) build -trimpath -buildvcs=false -ldflags "-s -w" -o ../nvs-server.exe .

# 章节版本控制走真实 git 仓库（go-git）：构建带 gitvcs 标签，运行时设 NVS_VCS_BACKEND=git
build-gitvcs:
	cd server && CGO_ENABLED=0 $(GO) build -tags gitvcs -trimpath -buildvcs=false -ldflags "-s -w" -o ../nvs-server-gitvcs.exe .

test-gitvcs:
	cd server && $(GO) test -tags gitvcs ./... -count=1

build-gm:
	@test -f go.gm.mod || (echo "缺少 go.gm.mod"; exit 1)
	make tidy-gm
	cd server && $(GO) build -modfile=../go.gm.mod -tags gm -trimpath -buildvcs=false -ldflags "-s -w" -o ../nvs-server-gm.exe .

build-gm-cgo:
	@test -f go.gm.mod || (echo "缺少 go.gm.mod"; exit 1)
	@echo "需要 TONGSUO_HOME 指向已编译（--enable-ntls）的 Tongsuo"
	make tidy-gm
	cd server && CGO_ENABLED=1 $(GO) build -modfile=../go.gm.mod -tags "gm tongsuo" -trimpath -buildvcs=false -ldflags "-s -w" -o ../nvs-server-gm-cgo.exe .

test:
	cd server && $(GO) test -tags nodist ./... -count=1

# 带真实前端产物的后端测试（需要先 make dist；用于验证 embed 本身）
test-embed:
	cd server && $(GO) test ./... -count=1

test-gm:
	cd server && $(GO) test -modfile=../go.gm.mod -tags gm ./... -count=1

# 首次/依赖变更后执行：为 go.gm.mod 生成 go.gm.sum（默认 go.mod 不受影响）
tidy-gm:
	cd server && $(GO) mod tidy -modfile=../go.gm.mod

# 构建前端并同步到 embed 源（Windows 下用 robocopy；其它平台用 cp）
dist:
	cd web && node node_modules/vite/bin/vite.js build
	@if command -v robocopy >/dev/null 2>&1; then \
		robocopy dist server/dist /MIR /XF *.gz *.br >/dev/null || true; \
	else \
		rm -rf server/dist && cp -a dist server/dist; \
	fi
	@test -f server/dist/index.html && echo "dist ok: server/dist/index.html"

# 产物自检：embed 目录必须有 index.html 且资源数量合理（防"空 embed 打进 exe"）
dist-check:
	@test -f server/dist/index.html || (echo "server/dist/index.html 缺失：先 make dist"; exit 1)
	@n=$$(ls server/dist/assets 2>/dev/null | wc -l); echo "assets=$$n"; test "$$n" -gt 20 || (echo "资源数量异常（$$n）"; exit 1)

# 启用仓库内 hooks（新克隆后执行一次）
hooks:
	@bash .githooks/install.sh

# 本地等价 CI（推送前自己跑一遍，和 CI 的 backend + frontend 对齐）
check:
	bash scripts/check-version.sh
	bash scripts/check-spa-roots.sh
	node scripts/audit-unresolved-components.mjs --strict
	# 后端走 nodist 轨：server/dist 不入库，新克隆里没它时 //go:embed all:dist 会直接编译失败；
	# nodist 只验证业务代码可编译/可测，发布物仍由 make build（不带标签）产出
	cd server && $(GO) build -tags nodist ./... && $(GO) vet -tags nodist ./... && $(GO) test -tags nodist ./... -count=1
	cd web && npm run build

# check + embed 冒烟（最接近 CI 的完整本地校验）
check-all: check dist dist-check
	bash scripts/scan-frontend-secrets.sh server/dist
	@echo "本地完整校验通过（发布前建议再跑一次 make build）"

# 打 tag 发布由 GitHub Actions 完成（.github/workflows/release.yml），本地只校验版本。
# ⚠️ 逻辑在 scripts/check-version.sh（纯 bash + node，**不需要 make**）：
#    本机若没有 make，直接 `bash scripts/check-version.sh`；
#    改版本只改唯一版本源 server/version/VERSION（或 `bash scripts/check-version.sh --set x.y.z` /
#    `--bump patch|minor|major`），脚本自动同步 package.json、package-lock 两个 root 字段与 README 徽章，
#    且不会碰依赖自己的 version —— 全文替换会改坏依赖树。
version:
	@bash scripts/check-version.sh

gm-audit:
	cd server && $(GO) run . gm-audit

credential-age:
	cd server && $(GO) run . credential-age

scan-secrets:
	bash scripts/scan-frontend-secrets.sh server/dist

clean:
	rm -f nvs-server.exe nvs-server-gm.exe nvs-server-gm-cgo.exe
