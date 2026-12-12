#!/usr/bin/env bash
# 用途：Playwright 浏览器缓存的唯一入口——校验路径归属、汇报内容、回收旧构建版本。
# 安全边界（只做这几件事）：
#   1) check 与 describe 严格只读，不创建、不删除任何文件；
#   2) prune 不带 DROP 时同样只读；带 DROP 才删除，且拒绝删除当前 driver 使用的构建号；
#   3) 缓存目录落在仓库内部时一律拒绝：否则污染工作区，且每个 worktree 各下一份。
# 明确不碰：缓存目录之外的任何路径，包括 Playwright driver（在 ms-playwright-go 下）。
# 用法：
#   bash scripts/browser-cache.sh check    "$BROWSER_CACHE" "$PWD"
#   bash scripts/browser-cache.sh describe "$BROWSER_CACHE" "$PWD"
#   bash scripts/browser-cache.sh prune    "$BROWSER_CACHE" "$PWD"
#   DROP=1181 bash scripts/browser-cache.sh prune "$BROWSER_CACHE" "$PWD"
#   DRY_RUN=1 DROP=1181 bash scripts/browser-cache.sh prune "$BROWSER_CACHE" "$PWD"
set -uo pipefail

# 把路径变成绝对路径并按段折叠 . 与 ..；不解析符号链接，避免依赖尚未存在的目录。
normalize_path() {
    local raw="$1" out="" seg old_ifs="$IFS"
    case "$raw" in
        /*) : ;;
        *) raw="$PWD/$raw" ;;
    esac
    IFS='/'
    set -f
    for seg in $raw; do
        case "$seg" in
            ''|.) : ;;
            ..) out="${out%/*}" ;;
            *) out="$out/$seg" ;;
        esac
    done
    set +f
    IFS="$old_ifs"
    printf '%s' "${out:-/}"
}

# 取真实路径：目录存在就直接解析；不存在就解析父目录再拼回末段，用于识破符号链接。
physical_path() {
    local path parent
    path="$(normalize_path "$1")"
    if [ -d "$path" ]; then
        (cd "$path" && pwd -P)
        return 0
    fi
    parent="$(dirname "$path")"
    if [ -d "$parent" ]; then
        printf '%s/%s' "$(cd "$parent" && pwd -P)" "$(basename "$path")"
    else
        printf '%s' "$path"
    fi
}

# 需要防护的仓库根目录：当前 worktree 根，以及主工作区根。
# worktree 的 .git 是文件，--git-common-dir 指回主仓库 .git，其父级即主工作区根。
repo_roots() {
    local repo="$1" common
    printf '%s\n' "$repo"
    common="$(git -C "$repo" rev-parse --path-format=absolute --git-common-dir 2>/dev/null)" || return 0
    [ -n "$common" ] || return 0
    dirname "$common"
}

# 缓存目录指向任一仓库内部时拒绝执行：会污染工作区，且每个 worktree 各自重下一次。
assert_outside_repo() {
    local cache root roots
    cache="$(physical_path "$1")"
    # 用 here-doc 而不是管道：管道会让 while 进入子 shell，exit 无法终止主脚本。
    roots="$(repo_roots "$2" | awk '!seen[$0]++')"
    while IFS= read -r root; do
        [ -n "$root" ] || continue
        root="$(physical_path "$root")"
        case "$cache" in
            "$root"|"$root"/*)
                printf '[FAIL] BROWSER_CACHE 指向仓库内部：%s\n' "$cache" >&2
                printf '       会污染工作区，且每个 worktree 各自重下一次；请改到仓库外的用户级目录。\n' >&2
                exit 1
                ;;
        esac
    done <<EOF
$roots
EOF
}

# 从 playwright-go driver 的 browsers.json 读当前 chromium 构建号；读不到时输出空串。
current_revision() {
    local driver_root="${PLAYWRIGHT_GO_CACHE:-$HOME/Library/Caches/ms-playwright-go}"
    local candidate json=""
    for candidate in "$driver_root"/[0-9]*/package/browsers.json; do
        [ -f "$candidate" ] && json="$candidate"
    done
    [ -n "$json" ] || return 0
    awk '/"name": "chromium"/ { want = 1; next }
         want && /"revision":/ { gsub(/[^0-9]/, ""); print; exit }' "$json"
}

describe() {
    local cache="$1" revision
    revision="$(current_revision)"
    printf '缓存目录: %s\n' "$cache"
    [ -n "$revision" ] && printf '当前 driver 需要: chromium-%s\n' "$revision"
    if [ -d "$cache" ]; then
        printf '已用体积: %s\n' "$(du -sh "$cache" 2>/dev/null | cut -f1)"
        printf '已装内容: %s\n' "$(ls "$cache" 2>/dev/null | tr '\n' ' ')"
    else
        printf '状态: 未安装，首次执行 make e2e-local 会下载约 539MiB（Chromium + Headless shell + ffmpeg）\n'
    fi
}

prune() {
    local cache="$1" revision name size mtime note dir drop_rev stale_rev=""
    revision="$(current_revision)"
    printf '缓存目录: %s\n' "$cache"
    if [ ! -d "$cache" ]; then
        printf '目录不存在，无需回收。\n'
        return 0
    fi
    printf '当前 driver 需要: %s\n\n' "${revision:-无法判定（driver 缓存缺失）}"
    printf '构建目录 / 体积 / 最后修改 / 说明\n'
    for dir in "$cache"/*/; do
        [ -d "$dir" ] || continue
        name="$(basename "$dir")"
        size="$(du -sh "$dir" 2>/dev/null | cut -f1)"
        mtime="$(stat -f '%Sm' -t '%Y-%m-%d' "$dir" 2>/dev/null || printf '-')"
        note='非浏览器构建目录，不属于本脚本回收范围'
        case "$name" in
            chromium[_-]*)
                if [ -n "$revision" ] && [ "${name##*-}" = "$revision" ]; then
                    note='当前 driver 使用中'
                else
                    note='非当前 driver 版本，其它 Playwright 项目可能仍在用'
                    stale_rev="${name##*-}"
                fi
                ;;
        esac
        printf '  %-34s %6s  %-10s %s\n' "$name" "$size" "$mtime" "$note"
    done

    if [ -z "${DROP:-}" ]; then
        if [ -n "$stale_rev" ]; then
            printf '\n未指定 DROP，仅列出不删除。回收示例：make browser-prune DROP=%s DRY_RUN=1\n' "$stale_rev"
        else
            printf '\n缓存内只有当前 driver 需要的版本，没有可回收对象。\n'
        fi
        return 0
    fi

    local -a drop_revs
    IFS=',' read -r -a drop_revs <<< "$DROP"
    for drop_rev in "${drop_revs[@]}"; do
        case "$drop_rev" in
            ''|*[!0-9]*)
                printf '[FAIL] DROP 需要数字构建号，实际为 %q\n' "$drop_rev" >&2
                exit 1
                ;;
        esac
        if [ -n "$revision" ] && [ "$drop_rev" = "$revision" ]; then
            printf '[FAIL] %s 是当前 driver 使用的构建号，拒绝删除\n' "$drop_rev" >&2
            exit 1
        fi
        for dir in "$cache/chromium-$drop_rev" "$cache/chromium_headless_shell-$drop_rev"; do
            [ -d "$dir" ] || continue
            if [ "${DRY_RUN:-}" = "1" ]; then
                printf '[dry-run] 将删除: %s\n' "$dir"
            else
                printf '删除: %s\n' "$dir"
                rm -rf -- "$dir"
            fi
        done
    done
}

MODE="${1:-}"
CACHE_DIR="${2:-}"
REPO_ROOT_DIR="${3:-$PWD}"

case "$MODE" in
    check|describe|prune) : ;;
    *)
        printf '用法: %s check|describe|prune <缓存目录> [仓库根目录]\n' "$0" >&2
        exit 2
        ;;
esac
if [ -z "$CACHE_DIR" ]; then
    printf '[FAIL] 缺少缓存目录参数\n' >&2
    exit 2
fi

assert_outside_repo "$CACHE_DIR" "$REPO_ROOT_DIR"

case "$MODE" in
    check) : ;;
    describe) describe "$CACHE_DIR" ;;
    prune) prune "$CACHE_DIR" ;;
esac
