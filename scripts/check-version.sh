#!/usr/bin/env bash
# 版本单一来源校验 / 同步 —— 不依赖 make（这台机器没有 make）
#
# 唯一版本源：server/version/VERSION（纯文本 x.y.z）
#   · 后端 server/version/version.go 用 //go:embed VERSION 编译期内嵌
#   · 前端 web/vite.config.ts 直接读取 VERSION 并 define 注入 __NVS_VERSION__
#   · CI / Release / Makefile 也统一从 VERSION 读取
#   · web/package.json、web/package-lock.json、README 徽章是自动同步的元数据
#
# 用法：
#   bash scripts/check-version.sh                  # 校验（默认，CI/本地通用）
#   bash scripts/check-version.sh --tag v4.2.0     # 额外校验 tag 与 VERSION 一致
#   bash scripts/check-version.sh --set 4.2.1      # 改 VERSION 并同步 npm 元数据与徽章
#   bash scripts/check-version.sh --bump patch     # patch|minor|major 顺延后同步
#   bash scripts/check-version.sh --help
#
# 退出码：0 一致 / 1 不一致或同步失败 / 2 用法错误
#
# ⚠️ package-lock.json 里还有多处 "version" 是依赖自己的版本号，绝不能全文替换；
#    这里只改「前两处」（root 与 packages[""]），并在改写前断言头部结构。

set -uo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT" || { echo "✗ 进不去项目根目录：$ROOT" >&2; exit 2; }

VERSION_FILE="server/version/VERSION"
SET_VER=""
BUMP=""
TAG_REF=""

usage() {
  cat <<'USAGE'
用法：bash scripts/check-version.sh [选项]

  （无参数）            校验唯一版本源与前后端元数据是否一致
  --tag <ref>          额外校验 tag 与版本一致（v4.2.0 与 4.2.0 都认）
  --set <x.y.z>        改唯一版本源 VERSION，并同步 npm 元数据与 README 徽章
  --bump patch|minor|major  自动顺延版本号并同步
  -h, --help           显示本帮助

唯一版本源：server/version/VERSION
  Go 后端：//go:embed VERSION · 前端：vite.config.ts 读取并 define 注入
  自动同步：web/package.json / web/package-lock.json（root + packages[""]）/ README.md 徽章
USAGE
}

die() { echo "✗ $*" >&2; exit "${2:-1}"; }

valid_ver() { printf '%s' "$1" | grep -qE '^[0-9]+\.[0-9]+\.[0-9]+$'; }

while [ $# -gt 0 ]; do
  case "$1" in
    --set)      [ $# -ge 2 ] || die "--set 需要一个版本号" 2; SET_VER="$2"; shift 2 ;;
    --set=*)    SET_VER="${1#*=}"; shift ;;
    --bump)     [ $# -ge 2 ] || die "--bump 需要 patch|minor|major" 2; BUMP="$2"; shift 2 ;;
    --bump=*)   BUMP="${1#*=}"; shift ;;
    --tag)      [ $# -ge 2 ] || die "--tag 需要一个 tag 名" 2; TAG_REF="$2"; shift 2 ;;
    --tag=*)    TAG_REF="${1#*=}"; shift ;;
    -h|--help)  usage; exit 0 ;;
    *)          echo "未知参数：$1" >&2; usage >&2; exit 2 ;;
  esac
done

[ -n "$SET_VER" ] && ! valid_ver "$SET_VER" && die "--set 的版本号必须形如 4.2.1（收到：$SET_VER）" 2
[ -n "$BUMP" ] && ! printf '%s' "$BUMP" | grep -qE '^(patch|minor|major)$' && die "--bump 仅接受 patch|minor|major（收到：$BUMP）" 2

command -v node >/dev/null 2>&1 || die "需要 node（web/package.json 与 lock 的版本要用它读写）"

read_source_version() {
  tr -d ' \t\r\n' < "$VERSION_FILE" 2>/dev/null || true
}

# ── 顺延计算（--bump） ──────────────────────────────────────────────────
if [ -n "$BUMP" ]; then
  CUR=$(read_source_version)
  valid_ver "$CUR" || die "唯一版本源 $VERSION_FILE 缺失或格式非法：$CUR"
  SET_VER=$(node -e '
    const [a,b,c] = process.argv[1].split(".").map(Number);
    const k = process.argv[2];
    console.log(k === "major" ? `${a+1}.0.0` : k === "minor" ? `${a}.${b+1}.0` : `${a}.${b}.${c+1}`);
  ' "$CUR" "$BUMP")
fi

# ── 同步改写（--set / --bump） ──────────────────────────────────────────
if [ -n "$SET_VER" ]; then
  printf '%s\n' "$SET_VER" > "$VERSION_FILE"
  node - "$SET_VER" "$VERSION_FILE" <<'NODE' || exit 1
const fs = require('fs');
const ver = process.argv[2];
const bad = (m) => { console.error('✗ ' + m); process.exit(1); };

// 1) package.json：只改顶层 version
{
  const p = 'web/package.json';
  const s = fs.readFileSync(p, 'utf8');
  const re = /("version"\s*:\s*")\d+\.\d+\.\d+(")/;
  if (!re.test(s)) bad('package.json 里找不到顶层 version');
  fs.writeFileSync(p, s.replace(re, '$1' + ver + '$2'));
}

// 2) package-lock.json：只改前两处（root 与 packages[""]）。
//    改写前先断言头部确实只有这两个 version，结构变了就拒绝，免得改坏依赖树。
{
  const p = 'web/package-lock.json';
  const s = fs.readFileSync(p, 'utf8');
  const head = s.slice(0, 800);
  const headHits = (head.match(/"version"\s*:\s*"\d+\.\d+\.\d+"/g) || []).length;
  if (headHits !== 2) {
    bad('package-lock.json 头部结构与预期不符（期望恰好 2 处 version，实际 ' + headHits + ' 处），已拒绝改写');
  }
  let seen = 0;
  const out = s.replace(/("version"\s*:\s*")\d+\.\d+\.\d+(")/g,
    (m, a, b) => (seen++ < 2 ? a + ver + b : m));
  fs.writeFileSync(p, out);
}

// 3) README.md：只改顶部徽章；「版本更新记录」里的历史标题不动
{
  const p = 'README.md';
  const s = fs.readFileSync(p, 'utf8');
  const re = /(badge\/version-)\d+\.\d+\.\d+(-)/;
  if (!re.test(s)) bad('README.md 里找不到 version 徽章（badge/version-x.y.z-）');
  fs.writeFileSync(p, s.replace(re, '$1' + ver + '$2'));
}

console.log('已更新唯一版本源 ' + process.argv[3] + ' → ' + ver + '，并同步 npm 元数据与 README 徽章');
NODE
  [ $? -eq 0 ] || exit 1
fi

# ── 校验 ────────────────────────────────────────────────────────────────
SOURCE_VER=$(read_source_version)
valid_ver "$SOURCE_VER" || die "读不到合法版本号：$VERSION_FILE（内容：${SOURCE_VER:-<空>}）"

grep -q '^//go:embed VERSION$' server/version/version.go \
  || die "server/version/version.go 必须通过 //go:embed VERSION 读取唯一版本源"
grep -q "server/version/VERSION" web/vite.config.ts \
  || die "web/vite.config.ts 必须从 server/version/VERSION 读取版本"

PKG_VER=$(node -p 'require("./web/package.json").version' 2>/dev/null || true)
read -r LOCK_ROOT LOCK_PKG <<<"$(node -e 'const l=require("./web/package-lock.json");const r=l.packages&&l.packages[""];console.log((l.version||"-")+" "+(r&&r.version||"-"))' 2>/dev/null || true)"
BADGE_VER=$(grep -oE 'badge/version-[0-9]+\.[0-9]+\.[0-9]+' README.md 2>/dev/null | head -1 | sed 's|badge/version-||' || true)

[ -n "$PKG_VER" ]   || die "读不到 web/package.json 的 version"
[ -n "$LOCK_ROOT" ] || die "读不到 web/package-lock.json 的 version"
[ -n "$BADGE_VER" ] || die "读不到 README.md 的 version 徽章"

FAIL=0
row() {
  if [ "$2" = "$SOURCE_VER" ]; then
    printf '  ✓ %-34s %s\n' "$1" "$2"
  else
    printf '  ✗ %-34s %s  （应为 %s）\n' "$1" "${2:-<空>}" "$SOURCE_VER"
    FAIL=1
  fi
}

echo "唯一版本源（$VERSION_FILE）：$SOURCE_VER"
echo
row "$VERSION_FILE (后端 embed)"   "$SOURCE_VER"
row "vite.config.ts (前端 define)" "$SOURCE_VER"
row "web/package.json"              "$PKG_VER"
row "web/package-lock.json root"    "$LOCK_ROOT"
row "web/package-lock.json pkg[\"\"]" "$LOCK_PKG"
row "README.md 徽章"                "$BADGE_VER"

if [ -n "$TAG_REF" ]; then
  TAG_VER="${TAG_REF#v}"
  if [ "$TAG_VER" = "$SOURCE_VER" ]; then
    printf '  ✓ %-34s %s\n' "tag" "$TAG_REF"
  else
    printf '  ✗ %-34s %s  （应为 v%s）\n' "tag" "$TAG_REF" "$SOURCE_VER"
    FAIL=1
  fi
fi

echo
if [ "$FAIL" -ne 0 ]; then
  echo "✗ 版本号不一致。一条命令同步：bash scripts/check-version.sh --set $SOURCE_VER"
  exit 1
fi

echo "✓ 版本号一致（$SOURCE_VER）"
