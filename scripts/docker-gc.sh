#!/usr/bin/env bash
# 用途：回收本机 Docker 磁盘，优先清掉历史回滚镜像与构建缓存，缓解磁盘压力。
# 安全边界（只做这几件事，不做更多）：
#   1) 只删 ydisks-xianyu-helper:rollback-* 前缀的镜像，且删除前必须确认无容器引用；
#   2) 只删 ydisks-xianyu-helper-functional-webui-e2e-test 测试镜像（可按需重建）；
#   3) 构建缓存与悬空卷清理由显式开关控制，默认不动，避免刚构建完就被清空。
# 明确不碰：运行中容器、生产镜像 ydisks-xianyu-helper:local / :functional、命名卷中的数据。
# 用法：
#   bash scripts/docker-gc.sh                  保留最近 2 个 rollback，清 e2e 测试镜像
#   KEEP=3 bash scripts/docker-gc.sh           保留最近 3 个 rollback
#   DRY_RUN=1 bash scripts/docker-gc.sh        只打印将删清单，不执行
#   PRUNE_BUILD_CACHE=1 bash scripts/docker-gc.sh   额外清空构建缓存（下次构建会从零开始）
set -uo pipefail

# 保留的回滚镜像数量；回滚余量至少要留一代，避免刚发布就失去退路。
KEEP="${KEEP:-2}"
# 生产运行镜像名，任何情况下都不能删除。
PROD_IMAGE="ydisks-xianyu-helper:local"
# 功能栈基镜像名，容器 e2e 的被测对象，不删。
FUNCTIONAL_IMAGE="ydisks-xianyu-helper:functional"
# 容器 e2e 专用测试镜像，约 3.2GB，可按需重建，默认回收。
E2E_TEST_IMAGE="ydisks-xianyu-helper-functional-webui-e2e-test:latest"

# 校验 KEEP 是正整数，避免空值或畸形输入把保留数算错。
case "$KEEP" in
    ''|*[!0-9]*)
        printf '[FAIL] KEEP 必须是正整数，实际为 %q\n' "$KEEP" >&2
        exit 1
        ;;
esac
if [ "$KEEP" -lt 1 ]; then
    printf '[FAIL] KEEP 至少为 1：必须保留一代回滚镜像\n' >&2
    exit 1
fi

# docker CLI 缺失时直接退出，不做任何猜测性清理。
if ! command -v docker >/dev/null 2>&1; then
    printf '[FAIL] 未找到 docker CLI\n' >&2
    exit 1
fi

# 打印清理前的磁盘占用，让回收效果可量化。
printf '[INFO] 清理前 Docker 占用：\n'
docker system df

# 收集回滚镜像：按创建时间倒序排列，只取 ydisks-xianyu-helper:rollback-* 前缀。
# 用 CreatedAt 排序而不是解析 tag 内的时间串，因为历史 tag 格式并不统一。
ROLLBACK_LIST="$(docker images --format '{{.CreatedAt}}\t{{.Repository}}:{{.Tag}}' \
    | grep -E 'ydisks-xianyu-helper:rollback-' \
    | sort -r \
    | cut -f2)"

# 统计回滚镜像总数，便于判断是否需要回收。
ROLLBACK_TOTAL=0
if [ -n "$ROLLBACK_LIST" ]; then
    ROLLBACK_TOTAL="$(printf '%s\n' "$ROLLBACK_LIST" | wc -l | tr -d ' ')"
fi
printf '[INFO] 回滚镜像 %s 个，保留最近 %s 个\n' "$ROLLBACK_TOTAL" "$KEEP"

# 待删清单：跳过前 KEEP 个（最新的），其余进入回收候选。
CANDIDATES=""
if [ "$ROLLBACK_TOTAL" -gt "$KEEP" ]; then
    CANDIDATES="$(printf '%s\n' "$ROLLBACK_LIST" | tail -n +"$((KEEP + 1))")"
fi

# 逐个候选校验容器引用；有引用说明仍在使用，必须跳过而不是强删。
DELETABLE=""
if [ -n "$CANDIDATES" ]; then
    while IFS= read -r image; do
        [ -z "$image" ] && continue
        # 生产镜像与基镜像即使误入候选也必须拦下。
        if [ "$image" = "$PROD_IMAGE" ] || [ "$image" = "$FUNCTIONAL_IMAGE" ]; then
            printf '[SKIP] 受保护镜像不参与回收：%s\n' "$image"
            continue
        fi
        # refs 是该镜像被容器引用的数量；非 0 表示仍在使用。
        refs="$(docker ps -a --filter "ancestor=$image" -q | wc -l | tr -d ' ')"
        if [ "$refs" -ne 0 ]; then
            printf '[SKIP] 仍被 %s 个容器引用：%s\n' "$refs" "$image"
            continue
        fi
        DELETABLE="${DELETABLE}${image}"$'\n'
    done <<< "$CANDIDATES"
fi

# 测试镜像同样先查引用再删；它不承载回滚职责，没有保留的必要。
if docker image inspect "$E2E_TEST_IMAGE" >/dev/null 2>&1; then
    e2e_refs="$(docker ps -a --filter "ancestor=$E2E_TEST_IMAGE" -q | wc -l | tr -d ' ')"
    if [ "$e2e_refs" -ne 0 ]; then
        printf '[SKIP] e2e 测试镜像仍被 %s 个容器引用\n' "$e2e_refs"
    else
        DELETABLE="${DELETABLE}${E2E_TEST_IMAGE}"$'\n'
    fi
fi

# 打印完整待删清单：先让人看清会删什么，再执行。
if [ -n "$DELETABLE" ]; then
    printf '[PLAN] 将删除以下镜像：\n'
    printf '%s' "$DELETABLE" | sed '/^$/d' | sed 's/^/  - /'
else
    printf '[INFO] 没有需要回收的镜像\n'
fi

# DRY_RUN 非空时只打印清单，不执行任何删除。
if [ -n "${DRY_RUN:-}" ]; then
    printf '[INFO] DRY_RUN 已开启，未执行任何删除\n'
    exit 0
fi

# 执行删除：逐条调用 rmi，单条失败不中断其余回收。
if [ -n "$DELETABLE" ]; then
    while IFS= read -r image; do
        [ -z "$image" ] && continue
        if docker rmi "$image" >/dev/null 2>&1; then
            printf '[OK] 已删除 %s\n' "$image"
        else
            printf '[WARN] 删除失败（可能已不存在）：%s\n' "$image"
        fi
    done <<< "$DELETABLE"
fi

# 构建缓存默认保留：刚构建完就清空会让下次构建回到 30~50 分钟。
if [ -n "${PRUNE_BUILD_CACHE:-}" ]; then
    printf '[INFO] 清空构建缓存（下次镜像构建将从零开始）\n'
    docker builder prune -af >/dev/null 2>&1 && printf '[OK] 构建缓存已清空\n'
fi

# 悬空卷默认保留：functional 栈 down 之后其数据卷也会变成「无引用」，
# 自动清理会悄悄丢掉下次要复用的测试数据，因此只在显式要求时执行。
if [ -n "${PRUNE_VOLUMES:-}" ]; then
    printf '[INFO] 清理无容器引用的卷（functional 栈数据卷也会被清）\n'
    docker volume prune -f >/dev/null 2>&1 && printf '[OK] 无引用卷已清理\n'
fi

# 打印清理后的占用，形成前后对照。
printf '[INFO] 清理后 Docker 占用：\n'
docker system df
