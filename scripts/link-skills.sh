#!/bin/sh
# link-skills.sh 把仓库内的 skill 源码链接到本机发行目录。
#
# 设计约定：skill 真源码在 docs/skills/<name>/；发行目录 .workbuddy/skills 与
# .agents/skills 只放符号链接。源码随仓库入库，软链由本脚本在本机生成，不入库，
# 因此在 Windows 上按 git 检出也不会把软链退化成普通文件。
#
# 用法：
#   sh scripts/link-skills.sh            # 只建项目级软链
#   sh scripts/link-skills.sh --user     # 同时建用户级软链（~/.workbuddy/skills 与 ~/.agents/skills）
#   sh scripts/link-skills.sh --force    # 已存在的同名真实目录先备份为 .bak-时间戳 再建链
#
# 退出码：0 全部成功；1 参数错误或存在冲突且未加 --force。

set -eu

# script_dir 是本脚本所在目录的绝对路径，用于定位仓库根。
script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
# repo_root 是仓库根目录。
repo_root=$(CDPATH= cd -- "$script_dir/.." && pwd)
# skills_src 是 skill 源码目录。
skills_src="$repo_root/docs/skills"

# link_user 表示是否同时建立用户级软链。
link_user=0
# force 表示是否覆盖同名真实目录。
force=0
# arg 是当前遍历到的命令行参数。
for arg in "$@"; do
  case "$arg" in
    --user) link_user=1 ;;
    --force) force=1 ;;
    -h|--help)
      sed -n '2,16p' "$0"
      exit 0
      ;;
    *)
      echo "未知参数: $arg（可用 --user / --force / --help）" >&2
      exit 1
      ;;
  esac
done

if [ ! -d "$skills_src" ]; then
  echo "未找到 skill 源码目录: $skills_src" >&2
  exit 1
fi

# link_one 把源码目录链接到目标位置。
# link_one 的参数：$1 是 skill 名，$2 是发行目录（父目录）。
link_one() {
  # name 是当前 skill 名。
  name=$1
  # target_dir 是发行目录。
  target_dir=$2
  # source 是该 skill 的源码绝对路径。
  source="$skills_src/$name"
  # dest 是发行目录下的链接位置。
  dest="$target_dir/$name"

  if [ ! -d "$source" ] || [ ! -f "$source/SKILL.md" ]; then
    echo "跳过 $name：源码缺少 SKILL.md（$source）" >&2
    return 1
  fi

  mkdir -p "$target_dir"

  if [ -L "$dest" ]; then
    # current 是现有链接指向；与期望一致则跳过，否则重建。
    current=$(readlink "$dest")
    if [ "$current" = "$source" ]; then
      echo "已就绪 $dest -> $source"
      return 0
    fi
    rm -f "$dest"
  elif [ -e "$dest" ]; then
    if [ "$force" -ne 1 ]; then
      echo "冲突 $dest 已存在且不是软链；加 --force 可备份后重建" >&2
      return 1
    fi
    # backup 是冲突目录的备份名，避免直接删除用户数据。
    backup="$dest.bak-$(date +%Y%m%d-%H%M%S)"
    mv "$dest" "$backup"
    echo "已备份 $dest -> $backup"
  fi

  ln -s "$source" "$dest"
  echo "已链接 $dest -> $source"
}

# failed 记录失败数量，用于最终退出码。
failed=0

# name 是当前 skill 名；逐个为 docs/skills 下的每个 skill 建链。
for name in $(ls "$skills_src"); do
  [ -d "$skills_src/$name" ] || continue
  link_one "$name" "$repo_root/.workbuddy/skills" || failed=$((failed + 1))
  link_one "$name" "$repo_root/.agents/skills" || failed=$((failed + 1))
  if [ "$link_user" -eq 1 ]; then
    link_one "$name" "$HOME/.workbuddy/skills" || failed=$((failed + 1))
    link_one "$name" "$HOME/.agents/skills" || failed=$((failed + 1))
  fi
done

if [ "$failed" -gt 0 ]; then
  echo "完成，但有 $failed 项失败" >&2
  exit 1
fi
echo "全部完成"
