#!/usr/bin/env bash
# Jotty (小记) — 一键安装与管理脚本
# 用法：
#   curl -fsSL https://raw.githubusercontent.com/Linyumoe/jotty/main/install.sh | sudo bash
#   sudo bash install.sh
# 安装后：在任意目录输入 `jotty`（或 `sudo jotty`）打开管理菜单。
#
# 子命令：install | update | uninstall | status | info | start | stop | restart |
#         port | backup | restore | firewall | about

set -u
set -o pipefail

SCRIPT_VERSION="1.0.0"
REPO="Linyumoe/jotty"
RAW_BASE="https://raw.githubusercontent.com/${REPO}/main"
RELEASE_BASE="https://github.com/${REPO}/releases/latest/download"

APP_DIR="/opt/jotty"
BIN="${APP_DIR}/jotty"
DATA_DIR="${APP_DIR}/data"
BACKUP_DIR="${APP_DIR}/backups"
INFO_FILE="${APP_DIR}/install-info.txt"
SERVICE_NAME="jotty"
SERVICE_FILE="/etc/systemd/system/${SERVICE_NAME}.service"
SELF_PATH="/usr/local/bin/jotty"
RUN_USER="jotty"
RUN_GROUP="jotty"

IN_MENU=0
TMP_DIR=""

# ---------- 输出样式 ----------
if [ -t 1 ]; then
  C_RESET=$'\033[0m'; C_BOLD=$'\033[1m'; C_DIM=$'\033[2m'
  C_RED=$'\033[31m'; C_GREEN=$'\033[32m'; C_YELLOW=$'\033[33m'
  C_BLUE=$'\033[34m'; C_CYAN=$'\033[36m'
else
  C_RESET=""; C_BOLD=""; C_DIM=""; C_RED=""; C_GREEN=""; C_YELLOW=""; C_BLUE=""; C_CYAN=""
fi

say()  { printf '%s\n' "$*"; }
info() { printf '%s[信息]%s %s\n' "$C_CYAN" "$C_RESET" "$*"; }
ok()   { printf '%s[成功]%s %s\n' "$C_GREEN" "$C_RESET" "$*"; }
warn() { printf '%s[提示]%s %s\n' "$C_YELLOW" "$C_RESET" "$*"; }
err()  { printf '%s[错误]%s %s\n' "$C_RED" "$C_RESET" "$*" >&2; }
line() { printf '%s\n' "------------------------------------------------------------"; }

cleanup() {
  if [ -n "${TMP_DIR:-}" ] && [ -d "$TMP_DIR" ]; then
    rm -rf "$TMP_DIR" 2>/dev/null || true
  fi
}
trap cleanup EXIT

require_root() {
  if [ "$(id -u)" -ne 0 ]; then
    err "需要 root 权限，请使用：sudo $0 ${1:-}"
    exit 1
  fi
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1
}

download_file() {
  # download_file <url> <dest>
  local url="$1" dest="$2"
  if need_cmd curl; then
    curl -fsSL --connect-timeout 10 --max-time 180 --retry 2 -o "$dest" "$url" && return 0
  fi
  if need_cmd wget; then
    wget -q -T 20 -O "$dest" "$url" && return 0
  fi
  return 1
}

usage() {
  cat <<EOF
Jotty (小记) 管理脚本 v${SCRIPT_VERSION}

用法：
  curl -fsSL ${RAW_BASE}/install.sh | sudo bash    首次一键安装
  sudo bash install.sh                             下载后安装
  sudo jotty                                       打开交互管理菜单（安装后可用）
  sudo jotty <子命令>                              执行单个管理操作

子命令：
  install      安装 Jotty（自动随机端口/用户名/密码）
  update       更新到最新 Release（自动备份，失败回滚）
  uninstall    卸载（必须手动输入 delete 确认）
  status       查看服务状态、端口、数据目录与磁盘占用
  info         查看 / 重置登录信息
  start|stop|restart   启动 / 停止 / 重启服务
  port         修改监听端口并重启服务
  backup       备份数据到 zip
  restore      从 zip 恢复数据（会先停止服务）
  firewall     放行当前端口（ufw / firewalld）
  about        关于本脚本与仓库
EOF
}

# ---------- 状态探测 ----------
is_installed() {
  [ -x "$BIN" ] || [ -f "$DATA_DIR/config.json" ] || [ -f "$SERVICE_FILE" ]
}

config_value() {
  # config_value <key>  — 从 config.json 粗略提取字符串字段（不依赖 jq）
  local key="$1" file="${DATA_DIR}/config.json"
  [ -f "$file" ] || return 1
  sed -n "s/.*\"${key}\"[[:space:]]*:[[:space:]]*\"\\([^\"]*\\)\".*/\\1/p" "$file" | head -1
}

config_listen() {
  local v
  v="$(config_value listen_addr || true)"
  [ -n "$v" ] && printf '%s' "$v" || printf '%s' "127.0.0.1:8080"
}

port_from_config() {
  local listen port
  listen="$(config_listen)"
  port="${listen##*:}"
  case "$port" in
    ''|*[!0-9]*) printf '%s' "8080" ;;
    *) printf '%s' "$port" ;;
  esac
}

info_get() {
  local key="$1"
  [ -f "$INFO_FILE" ] || return 1
  sed -n "s/^${key}=//p" "$INFO_FILE" | head -1
}

info_write_all() {
  # info_write_all <site_url> <port> <username> <password> <created_at> <firewall>
  mkdir -p "$APP_DIR"
  umask 077
  cat > "$INFO_FILE" <<EOF
SITE_URL=$1
PORT=$2
USERNAME=$3
PASSWORD=$4
CREATED_AT=$5
FIREWALL=$6
EOF
  chmod 0600 "$INFO_FILE"
  umask 022
}

info_set() {
  local key="$1" value="$2" tmp
  mkdir -p "$APP_DIR"
  tmp="$(mktemp)"
  if [ -f "$INFO_FILE" ]; then
    grep -v "^${key}=" "$INFO_FILE" > "$tmp" 2>/dev/null || true
  fi
  printf '%s=%s\n' "$key" "$value" >> "$tmp"
  install -m 0600 "$tmp" "$INFO_FILE"
  rm -f "$tmp"
}

is_service_active() {
  need_cmd systemctl && systemctl is-active --quiet "$SERVICE_NAME" 2>/dev/null
}

# ---------- 随机与网络 ----------
rand_string() {
  # rand_string <length> <charset>
  local n="$1" set="$2"
  LC_ALL=C tr -dc "$set" < /dev/urandom 2>/dev/null | head -c "$n" || true
}

rand_port() {
  local n port
  for n in $(seq 1 50); do
    port=$(( (RANDOM * 7 + RANDOM + 20000) % 10000 + 20000 ))
    if ! port_in_use "$port"; then
      printf '%s' "$port"
      return 0
    fi
  done
  printf '%s' "$(( (RANDOM % 10000) + 20000 ))"
}

port_in_use() {
  local port="$1"
  if need_cmd ss; then
    if ss -ltn 2>/dev/null | awk 'NR>1 {print $4}' | grep -Eq "[:.]${port}$"; then return 0; fi
  fi
  if need_cmd netstat; then
    if netstat -ltn 2>/dev/null | awk 'NR>2 {print $4}' | grep -Eq "[:.]${port}$"; then return 0; fi
  fi
  if need_cmd lsof; then
    if lsof -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1; then return 0; fi
  fi
  return 1
}

detect_public_ip() {
  local ip="" url
  for url in "https://api.ipify.org" "https://ipv4.icanhazip.com" "https://ifconfig.me/ip"; do
    ip="$(curl -fsS --max-time 4 "$url" 2>/dev/null | tr -d '[:space:]' || true)"
    if [[ "$ip" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]]; then
      printf '%s' "$ip"
      return 0
    fi
  done
  ip="$(hostname -I 2>/dev/null | awk '{print $1}' || true)"
  if [[ "$ip" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ ]]; then
    printf '%s' "$ip"
    return 0
  fi
  printf '%s' "127.0.0.1"
}

detect_arch() {
  local m
  m="$(uname -m 2>/dev/null || echo unknown)"
  case "$m" in
    x86_64|amd64|x64) printf '%s' "amd64" ;;
    aarch64|arm64|armv8*) printf '%s' "arm64" ;;
    *) return 1 ;;
  esac
}

health_check() {
  # health_check <port> [tries]
  local port="$1" tries="${2:-30}" i
  for i in $(seq 1 "$tries"); do
    if curl -fsS --max-time 2 "http://127.0.0.1:${port}/__health" 2>/dev/null | grep -q "jotty-health-ok"; then
      return 0
    fi
    sleep 0.5
  done
  return 1
}

# ---------- systemd 单元 ----------
write_service_file() {
  mkdir -p "$(dirname "$SERVICE_FILE")"
  cat > "$SERVICE_FILE" <<EOF
[Unit]
Description=Jotty (小记) — self-hosted memo site
Documentation=https://github.com/${REPO}
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=${RUN_USER}
Group=${RUN_GROUP}
WorkingDirectory=${APP_DIR}
ExecStart=${BIN} serve --data-dir ${DATA_DIR}
Restart=always
RestartSec=3
LimitNOFILE=65535
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=full
ProtectHome=true
ReadWritePaths=${DATA_DIR}

[Install]
WantedBy=multi-user.target
EOF
  chmod 0644 "$SERVICE_FILE"
  systemctl daemon-reload
}

ensure_systemd() {
  if ! need_cmd systemctl || [ ! -d /run/systemd/system ]; then
    err "当前环境未运行 systemd，无法安装为系统服务。请在 Debian/Ubuntu 等使用 systemd 的 VPS 上运行，或参考 README 手动部署。"
    return 1
  fi
  if [ ! -f "$SERVICE_FILE" ]; then
    return 0
  fi
  return 0
}

# ---------- 安装自身 ----------
install_self() {
  local src="" tmp=""
  mkdir -p "$(dirname "$SELF_PATH")"
  if [ -n "${BASH_SOURCE[0]:-}" ] && [ -f "${BASH_SOURCE[0]}" ]; then
    src="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/$(basename "${BASH_SOURCE[0]}")"
    if [ "$src" != "$SELF_PATH" ]; then
      install -m 0755 "$src" "$SELF_PATH" 2>/dev/null || true
    fi
  fi
  if [ ! -x "$SELF_PATH" ] || [ "${BASH_SOURCE[0]:-}" = "" ]; then
    tmp="$(mktemp)"
    if download_file "${RAW_BASE}/install.sh" "$tmp"; then
      # 简单校验：必须包含菜单标识，避免下载到错误页面
      if grep -q "欢迎使用 Jotty 管理脚本" "$tmp" 2>/dev/null; then
        install -m 0755 "$tmp" "$SELF_PATH" 2>/dev/null || true
      fi
    fi
    rm -f "$tmp"
  fi
  if [ -x "$SELF_PATH" ]; then
    ok "管理命令已安装：${SELF_PATH}（任意目录输入 jotty 即可打开菜单）"
  else
    warn "管理命令写入 ${SELF_PATH} 失败，可直接运行：sudo bash install.sh 或 sudo ${BIN} --help"
  fi
}

# ---------- 防火墙 ----------
open_firewall_port() {
  local port="$1" opened=""
  if need_cmd ufw && ufw status 2>/dev/null | grep -qi "^Status: active"; then
    if ufw allow "${port}/tcp" >/dev/null 2>&1; then opened="ufw"; fi
  elif need_cmd firewall-cmd && need_cmd systemctl && systemctl is-active --quiet firewalld 2>/dev/null; then
    if firewall-cmd --permanent --add-port="${port}/tcp" >/dev/null 2>&1 && firewall-cmd --reload >/dev/null 2>&1; then
      opened="firewalld"
    fi
  fi
  printf '%s' "$opened"
}

close_firewall_port() {
  local port="$1" fw="$2"
  case "$fw" in
    ufw) need_cmd ufw && ufw delete allow "${port}/tcp" >/dev/null 2>&1 || true ;;
    firewalld) need_cmd firewall-cmd && firewall-cmd --permanent --remove-port="${port}/tcp" >/dev/null 2>&1 && firewall-cmd --reload >/dev/null 2>&1 || true ;;
    *) ;;
  esac
}

# ==========================================================================
# 安装
# ==========================================================================
cmd_install() {
  require_root install
  if is_installed; then
    if [ "$IN_MENU" = "1" ]; then
      warn "Jotty 已安装。如需重新安装，请先选择 3 卸载。"
      return 0
    fi
    info "检测到 Jotty 已安装，正在打开管理菜单…"
    sleep 0.6
    main_menu
    return 0
  fi

  if [ "$(uname -s 2>/dev/null || true)" != "Linux" ]; then
    err "仅支持 Linux 系统（当前：$(uname -s 2>/dev/null || echo unknown)）。"
    return 1
  fi
  local arch
  if ! arch="$(detect_arch)"; then
    err "不支持的 CPU 架构：$(uname -m 2>/dev/null || echo unknown)（仅支持 amd64 / arm64）。"
    return 1
  fi
  if ! ensure_systemd; then return 1; fi
  if ! need_cmd curl && ! need_cmd wget; then
    err "需要 curl 或 wget 以下载安装文件，请先安装其中一个。"
    return 1
  fi
  if ! need_cmd sha256sum; then
    err "需要 sha256sum 校验下载文件（coreutils）。"
    return 1
  fi

  say "${C_BOLD}开始安装 Jotty (小记)…${C_RESET}"
  info "系统架构：linux/${arch} · 仓库：github.com/${REPO}"

  TMP_DIR="$(mktemp -d)"
  local asset="jotty-linux-${arch}"
  local tmp_bin="${TMP_DIR}/jotty" sums="${TMP_DIR}/SHA256SUMS"

  info "下载最新 Release 二进制 ${asset}…"
  if ! download_file "${RELEASE_BASE}/${asset}" "$tmp_bin"; then
    err "下载二进制失败，请检查网络后重试（${RELEASE_BASE}/${asset}）。"
    return 1
  fi
  if ! download_file "${RELEASE_BASE}/SHA256SUMS" "$sums"; then
    err "下载 SHA256SUMS 失败，无法校验下载文件，已中止安装。"
    return 1
  fi
  local expected actual
  expected="$(awk -v f="$asset" '$2 == f || $2 == "*"f {print $1}' "$sums" | head -1)"
  actual="$(sha256sum "$tmp_bin" | awk '{print $1}')"
  if [ -z "$expected" ] || [ "$expected" != "$actual" ]; then
    err "SHA256 校验失败，下载文件可能已损坏，已中止安装。"
    return 1
  fi
  ok "SHA256 校验通过（${actual:0:16}…）"

  # 系统用户
  if ! id -u "$RUN_USER" >/dev/null 2>&1; then
    local nologin="/usr/sbin/nologin"
    [ -x "$nologin" ] || nologin="/sbin/nologin"
    [ -x "$nologin" ] || nologin="/bin/false"
    useradd --system --home-dir "$APP_DIR" --shell "$nologin" --user-group "$RUN_USER" >/dev/null 2>&1 \
      || useradd --system --home-dir "$APP_DIR" --shell "$nologin" "$RUN_USER" >/dev/null 2>&1 \
      || { err "创建系统用户 ${RUN_USER} 失败。"; return 1; }
  fi
  local run_group
  run_group="$(id -gn "$RUN_USER" 2>/dev/null || echo "$RUN_USER")"
  RUN_GROUP="$run_group"

  # 目录与权限（v3.43：程序目录对服务用户组可写，供后台一键更新原子替换二进制）
  mkdir -p "$APP_DIR" "$DATA_DIR" "$BACKUP_DIR"
  chmod 0775 "$APP_DIR"
  chown root:"${RUN_GROUP}" "$APP_DIR"
  chown -R "${RUN_USER}:${RUN_GROUP}" "$DATA_DIR"
  chmod 0700 "$DATA_DIR" "$BACKUP_DIR"
  chown root:root "$BACKUP_DIR"

  # 安装二进制
  install -m 0755 "$tmp_bin" "$BIN"

  # 随机端口 / 用户名 / 密码
  local port username password
  port="$(rand_port)"
  username="jotty_$(rand_string 4 'abcdefghijklmnopqrstuvwxyz0123456789')"
  password="$(rand_string 16 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789')"
  if [ "${#username}" -lt 6 ] || [ "${#password}" -lt 16 ]; then
    err "生成随机凭据失败，请重试。"
    return 1
  fi

  local ip host site_url
  ip="$(detect_public_ip)"
  host="$ip"
  case "$ip" in *:*) host="[${ip}]" ;; esac
  site_url="http://${host}:${port}"

  info "初始化站点（端口 ${port}，站长 ${username}）…"
  if ! "$BIN" init --data-dir "$DATA_DIR" --listen "0.0.0.0:${port}" --site-url "$site_url" --username "$username" --password "$password" >/dev/null 2>&1; then
    err "初始化数据目录失败，请检查目录权限后重试。"
    return 1
  fi
  chown -R "${RUN_USER}:${RUN_GROUP}" "$DATA_DIR"
  chmod 0700 "$DATA_DIR"

  # systemd 服务
  write_service_file
  systemctl enable --now "$SERVICE_NAME" >/dev/null 2>&1 || true
  if ! is_service_active; then
    err "服务启动失败，请执行 journalctl -u ${SERVICE_NAME} -n 50 --no-pager 查看日志。"
    return 1
  fi
  if ! health_check "$port" 40; then
    err "健康检查未通过（http://127.0.0.1:${port}/__health）。请检查服务日志。"
    return 1
  fi
  ok "服务已启动并通过健康检查"

  # 防火墙（仅当处于启用状态时自动放行）
  local fw
  fw="$(open_firewall_port "$port")"
  if [ -n "$fw" ]; then
    ok "已在 ${fw} 中放行 TCP ${port} 端口"
  fi

  # 写入登录信息（0600）
  local now
  now="$(date '+%Y-%m-%d %H:%M:%S %Z' 2>/dev/null || date)"
  info_write_all "$site_url" "$port" "$username" "$password" "$now" "$fw"

  # 安装管理脚本自身
  install_self

  say ""
  line
  say "${C_GREEN}${C_BOLD}Jotty 安装完成！${C_RESET}"
  line
  say "  访问地址：${C_BOLD}${site_url}${C_RESET}"
  say "  管理员用户名：${C_BOLD}${username}${C_RESET}"
  say "  管理员密码：${C_BOLD}${password}${C_RESET}"
  say "  监听端口：${port}    数据目录：${DATA_DIR}"
  say "  登录信息已保存到 ${INFO_FILE}（仅 root 可读）"
  line
  say "${C_YELLOW}提示：${C_RESET}"
  say "  1. 云服务器安全组同样需放行 TCP ${port} 端口，否则无法从公网访问。"
  say "  2. 登录后可在「后台 → 站点」把站点地址改为你的 https 域名（会自动提示一键填入），在「后台 → 系统」修改端口，在「账户设置」修改用户名与密码。"
  say "  3. 之后在任意目录输入 ${C_BOLD}jotty${C_RESET} 即可打开管理菜单。"
  say "  4. 建议尽快配置域名与 HTTPS 反向代理；如使用反代，请将反代目标指向 127.0.0.1:${port} 并核对不会暴露 /opt/jotty 或 data 目录。"
  line
  return 0
}

# ==========================================================================
# 更新（自动备份 + 失败回滚）
# ==========================================================================
cmd_update() {
  require_root update
  if ! is_installed || [ ! -x "$BIN" ]; then
    err "尚未安装 Jotty，请先执行安装。"
    return 1
  fi
  # v3.43: 让后台「一键更新」可以在服务用户身份下原子替换二进制。
  local run_group
  run_group="$(id -gn "$RUN_USER" 2>/dev/null || echo "$RUN_GROUP")"
  chown root:"${run_group}" "$APP_DIR" 2>/dev/null || true
  chmod 0775 "$APP_DIR" 2>/dev/null || true
  local arch
  if ! arch="$(detect_arch)"; then
    err "不支持的 CPU 架构：$(uname -m 2>/dev/null || echo unknown)。"
    return 1
  fi
  local port asset tmp_dir tmp_bin sums expected actual backup
  port="$(port_from_config)"
  asset="jotty-linux-${arch}"
  tmp_dir="$(mktemp -d)"
  tmp_bin="${tmp_dir}/jotty"
  sums="${tmp_dir}/SHA256SUMS"

  info "下载最新 Release（${asset}）…"
  if ! download_file "${RELEASE_BASE}/${asset}" "$tmp_bin"; then
    err "下载二进制失败，请检查网络后重试。"
    rm -rf "$tmp_dir"
    return 1
  fi
  if ! download_file "${RELEASE_BASE}/SHA256SUMS" "$sums"; then
    err "下载 SHA256SUMS 失败，已中止更新。"
    rm -rf "$tmp_dir"
    return 1
  fi
  expected="$(awk -v f="$asset" '$2 == f || $2 == "*"f {print $1}' "$sums" | head -1)"
  actual="$(sha256sum "$tmp_bin" | awk '{print $1}')"
  if [ -z "$expected" ] || [ "$expected" != "$actual" ]; then
    err "SHA256 校验失败，已中止更新（现有版本未改动）。"
    rm -rf "$tmp_dir"
    return 1
  fi
  ok "新版本下载并校验通过"
  if [ "$actual" = "$(sha256sum "$BIN" | awk '{print $1}')" ]; then
    info "当前已是最新版本，无需更新。"
    rm -rf "$tmp_dir"
    return 0
  fi

  # 更新前自动备份数据
  mkdir -p "$BACKUP_DIR"
  backup="${BACKUP_DIR}/pre-update-$(date '+%Y%m%d-%H%M%S').zip"
  info "更新前自动备份数据到 ${backup} …"
  if ! "$BIN" backup --data-dir "$DATA_DIR" --out "$backup" >/dev/null 2>&1; then
    err "自动备份失败，为保证数据安全已中止更新。"
    rm -rf "$tmp_dir"
    return 1
  fi
  ok "备份完成：${backup}"

  info "停止服务并替换二进制…"
  systemctl stop "$SERVICE_NAME" >/dev/null 2>&1 || true
  cp -p "$BIN" "${BIN}.bak" 2>/dev/null || true
  if ! install -m 0755 "$tmp_bin" "$BIN"; then
    err "写入新二进制失败，正在恢复旧版本…"
    systemctl start "$SERVICE_NAME" >/dev/null 2>&1 || true
    rm -rf "$tmp_dir"
    return 1
  fi
  systemctl start "$SERVICE_NAME" >/dev/null 2>&1 || true

  if health_check "$port" 40; then
    rm -rf "$tmp_dir"
    ok "更新成功！当前版本：$("$BIN" version 2>/dev/null || echo unknown)"
    info "旧版本已保留为 ${BIN}.bak；数据目录未改动。本次表结构有变更时，需按发版说明删除 data/app.db 重建。"
    return 0
  fi

  err "新版本健康检查失败，正在自动回滚…"
  systemctl stop "$SERVICE_NAME" >/dev/null 2>&1 || true
  if [ -f "${BIN}.bak" ]; then
    cp -p "${BIN}.bak" "$BIN" 2>/dev/null || install -m 0755 "${BIN}.bak" "$BIN"
  fi
  systemctl start "$SERVICE_NAME" >/dev/null 2>&1 || true
  rm -rf "$tmp_dir"
  if health_check "$port" 40; then
    warn "已回滚到旧版本，服务恢复运行。数据备份位于：${backup}"
  else
    err "回滚后服务仍未通过健康检查，请执行 journalctl -u ${SERVICE_NAME} -n 80 --no-pager 排查。"
  fi
  return 1
}

# ==========================================================================
# 卸载（必须手动输入 delete）
# ==========================================================================
cmd_uninstall() {
  require_root uninstall
  if ! is_installed; then
    warn "未检测到 Jotty 安装。"
    return 0
  fi
  local port fw
  port="$(port_from_config)"
  fw="$(info_get FIREWALL || true)"

  say ""
  printf '%s%s\n' "$C_RED" "============================================================"
  printf '%s\n' "  警告：卸载将永久删除以下全部内容，且不可恢复！"
  printf '%s\n' "  - /opt/jotty 全部内容（程序、数据库、全部笔记、图片、头像、"
  printf '%s\n' "    配置、备份）"
  printf '%s\n' "  - systemd 服务 ${SERVICE_FILE}"
  printf '%s\n' "  - 管理命令 ${SELF_PATH}"
  printf '%s%s\n' "============================================================" "$C_RESET"
  say ""
  local answer=""
  printf '如确认卸载，请手动输入 %sdelete%s（完全匹配）；输入其他内容或直接回车取消：' "$C_BOLD" "$C_RESET"
  read -r answer || true
  if [ "$answer" != "delete" ]; then
    warn "已取消卸载，未删除任何内容。"
    return 0
  fi

  info "停止并禁用服务…"
  systemctl disable --now "$SERVICE_NAME" >/dev/null 2>&1 || true
  rm -f "$SERVICE_FILE"
  systemctl daemon-reload >/dev/null 2>&1 || true

  if [ -n "$fw" ] && [ -n "$port" ]; then
    info "关闭之前放行的防火墙端口 ${port}（${fw}）…"
    close_firewall_port "$port" "$fw"
  fi

  info "删除 /opt/jotty 与 ${SELF_PATH}…"
  rm -rf "$APP_DIR"
  rm -f "$SELF_PATH"
  ok "Jotty 已卸载完成。"
  if [ "$IN_MENU" = "1" ]; then
    exit 0
  fi
  return 0
}

# ==========================================================================
# 状态 / 登录信息 / 启动停止
# ==========================================================================
cmd_status() {
  if ! is_installed; then
    warn "Jotty 尚未安装。"
    return 0
  fi
  local port listen site
  listen="$(config_listen)"
  port="$(port_from_config)"
  site="$(info_get SITE_URL || true)"
  say "${C_BOLD}Jotty 运行状态${C_RESET}"
  line
  if need_cmd systemctl; then
    local state
    state="$(systemctl is-active "$SERVICE_NAME" 2>/dev/null || true)"
    case "$state" in
      active) say "  服务状态：${C_GREEN}运行中 (active)${C_RESET}" ;;
      *) say "  服务状态：${C_RED}${state:-unknown}${C_RESET}" ;;
    esac
    systemctl show "$SERVICE_NAME" -p ActiveEnterTimestamp -p MainPID -p Restart --value 2>/dev/null | paste -sd ' ' - 2>/dev/null | awk '{print "  启动信息：", $0}' | head -1 >/dev/null 2>&1 || true
  fi
  say "  监听地址：${listen}"
  say "  访问地址：${site:-（未知）}"
  say "  数据目录：${DATA_DIR}"
  say "  版本信息：$("$BIN" version 2>/dev/null || echo unknown)"
  if [ -d "$APP_DIR" ]; then
    say "  磁盘占用：$(du -sh "$APP_DIR" 2>/dev/null | awk '{print $1}')（/opt/jotty）"
  fi
  say "  健康检查：$(curl -fsS --max-time 2 "http://127.0.0.1:${port}/__health" 2>/dev/null || echo '未响应')"
  line
}

cmd_info() {
  if ! is_installed; then
    warn "Jotty 尚未安装。"
    return 0
  fi
  local site port username password created
  site="$(info_get SITE_URL || true)"
  port="$(info_get PORT || true)"
  username="$(info_get USERNAME || true)"
  password="$(info_get PASSWORD || true)"
  created="$(info_get CREATED_AT || true)"
  [ -n "$port" ] || port="$(port_from_config)"
  if [ -z "$username" ]; then
    err "未找到登录信息文件 ${INFO_FILE}。"
    return 1
  fi
  say "${C_BOLD}Jotty 登录信息${C_RESET}"
  line
  say "  访问地址：${site:-（未知）}"
  say "  用户名：  ${username}"
  say "  密码：    ${password:-（未记录）}"
  say "  端口：    ${port}"
  [ -n "$created" ] && say "  安装时间：${created}"
  say "  信息来源：${INFO_FILE}（仅 root 可读）"
  line
  local input=""
  printf '输入 %sr%s 重置管理员密码并吊销全部会话，直接回车返回：' "$C_BOLD" "$C_RESET"
  read -r input || true
  case "$input" in
    r|R|reset)
      local newpass
      newpass="$(rand_string 16 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789')"
      if [ "${#newpass}" -lt 16 ]; then
        err "生成随机密码失败。"
        return 1
      fi
      if "$BIN" passwd --data-dir "$DATA_DIR" --username "$username" --password "$newpass" >/dev/null 2>&1; then
        info_set PASSWORD "$newpass"
        ok "密码已重置，该账号全部登录会话已失效。"
        say "  用户名：${username}"
        say "  新密码：${C_BOLD}${newpass}${C_RESET}"
        warn "请立即使用新密码登录，并妥善保管（不会再显示第二次，可用本菜单再次重置）。"
      else
        err "重置密码失败，请检查用户名是否正确或查看服务日志。"
        return 1
      fi
      ;;
    *) ;;
  esac
}

cmd_service() {
  # cmd_service start|stop|restart
  local action="$1"
  require_root "$action"
  if ! is_installed; then
    err "尚未安装 Jotty。"
    return 1
  fi
  case "$action" in
    start) systemctl start "$SERVICE_NAME" ;;
    stop) systemctl stop "$SERVICE_NAME" ;;
    restart) systemctl restart "$SERVICE_NAME" ;;
  esac
  sleep 1
  if is_service_active; then
    local port
    port="$(port_from_config)"
    if health_check "$port" 20; then
      ok "服务已${action}并通过健康检查（端口 ${port}）。"
    else
      warn "服务进程已启动，但健康检查暂未通过，请稍候或查看日志。"
    fi
  else
    err "服务${action}后未处于运行状态，请执行 journalctl -u ${SERVICE_NAME} -n 50 --no-pager 查看原因。"
    return 1
  fi
}

# ==========================================================================
# 备份 / 恢复
# ==========================================================================
cmd_backup() {
  require_root backup
  if ! is_installed; then
    err "尚未安装 Jotty。"
    return 1
  fi
  mkdir -p "$BACKUP_DIR"
  local def out
  def="${BACKUP_DIR}/backup-$(date '+%Y%m%d-%H%M%S').zip"
  printf '备份输出路径（直接回车使用默认：%s）：' "$def"
  read -r out || true
  out="${out:-$def}"
  case "$out" in
    /*) ;;
    *) out="$(pwd)/${out}" ;;
  esac
  mkdir -p "$(dirname "$out")" 2>/dev/null || true
  if [ -e "$out" ]; then
    local ow=""
    printf '文件已存在，是否覆盖？[y/N]：'
    read -r ow || true
    case "$ow" in y|Y|yes|YES) ;; *) info "已取消备份。"; return 0 ;; esac
  fi
  info "正在备份数据（SQLite 在线快照 + 配置 + 上传文件）…"
  if "$BIN" backup --data-dir "$DATA_DIR" --out "$out"; then
    ok "备份完成：${out}（$(du -h "$out" 2>/dev/null | awk '{print $1}')）"
    warn "备份包含 config.json 密钥与非公开图片，请妥善保管或转存到服务器之外。"
  else
    err "备份失败。"
    return 1
  fi
}

cmd_restore() {
  require_root restore
  if ! is_installed || [ ! -x "$BIN" ]; then
    err "尚未安装 Jotty。"
    return 1
  fi
  say "可用备份（${BACKUP_DIR}）："
  local found=0 f
  if [ -d "$BACKUP_DIR" ]; then
    for f in "$BACKUP_DIR"/*.zip; do
      [ -f "$f" ] || continue
      found=1
      say "  $f ($(du -h "$f" 2>/dev/null | awk '{print $1}'))"
    done
  fi
  [ "$found" = "1" ] || say "  （目录中没有 .zip 备份）"
  local def="" input=""
  def="$(ls -1t "$BACKUP_DIR"/*.zip 2>/dev/null | head -1 || true)"
  printf '要恢复的备份文件路径（直接回车使用最新备份：%s）：' "${def:-无}"
  read -r input || true
  input="${input:-$def}"
  if [ -z "$input" ] || [ ! -f "$input" ]; then
    err "备份文件不存在：${input:-（空）}"
    return 1
  fi
  local confirm=""
  warn "恢复会覆盖当前数据目录 ${DATA_DIR} 的全部内容！"
  printf '确认恢复？输入 yes 继续，其他任意输入取消：'
  read -r confirm || true
  if [ "$confirm" != "yes" ]; then
    info "已取消恢复。"
    return 0
  fi
  info "停止服务…"
  systemctl stop "$SERVICE_NAME" >/dev/null 2>&1 || true
  info "正在校验并恢复备份…"
  if ! "$BIN" restore --data-dir "$DATA_DIR" --from "$input"; then
    err "恢复失败，正在尝试重新启动原服务…"
    systemctl start "$SERVICE_NAME" >/dev/null 2>&1 || true
    return 1
  fi
  chown -R "${RUN_USER}:${RUN_GROUP}" "$DATA_DIR" 2>/dev/null || true
  chmod 0700 "$DATA_DIR"
  systemctl start "$SERVICE_NAME" >/dev/null 2>&1 || true
  local newport
  newport="$(port_from_config)"
  if health_check "$newport" 30; then
    ok "恢复完成，服务已启动（端口 ${newport}）。"
    info "如备份中的监听端口与之前不同，请同步更新反向代理目标与防火墙规则。"
  else
    err "数据已恢复，但服务健康检查未通过，请执行 journalctl -u ${SERVICE_NAME} -n 80 --no-pager 排查。"
    return 1
  fi
}

# ==========================================================================
# 修改端口
# ==========================================================================
cmd_change_port() {
  require_root port
  if ! is_installed; then
    err "尚未安装 Jotty。"
    return 1
  fi
  local oldport oldlisten newport input=""
  oldport="$(port_from_config)"
  oldlisten="$(config_listen)"
  say "当前监听地址：${oldlisten}"
  printf '请输入新的监听端口（1–65535，推荐 20000–29999，直接回车取消）：'
  read -r input || true
  newport="$(printf '%s' "$input" | tr -d '[:space:]')"
  if [ -z "$newport" ]; then
    info "已取消。"
    return 0
  fi
  case "$newport" in
    *[!0-9]*) err "端口必须是数字。"; return 1 ;;
  esac
  if [ "$newport" -lt 1 ] || [ "$newport" -gt 65535 ]; then
    err "端口需在 1–65535 之间。"
    return 1
  fi
  if [ "$newport" = "$oldport" ]; then
    info "新端口与当前端口相同，无需修改。"
    return 0
  fi
  if port_in_use "$newport"; then
    err "端口 ${newport} 已被占用，请换一个端口。"
    return 1
  fi
  local cfg="${DATA_DIR}/config.json" bak
  bak="$(mktemp)"
  cp -p "$cfg" "$bak"
  local newlisten="0.0.0.0:${newport}"
  sed -i -E "s/(\"listen_addr\"[[:space:]]*:[[:space:]]*\")[^\"]*(\")/\1${newlisten}\2/" "$cfg"
  if ! grep -q "\"listen_addr\"[[:space:]]*:[[:space:]]*\"${newlisten}\"" "$cfg"; then
    err "写入 config.json 失败，已保留原配置。"
    cp -p "$bak" "$cfg"
    rm -f "$bak"
    return 1
  fi
  chown "${RUN_USER}:${RUN_GROUP}" "$cfg" 2>/dev/null || true
  chmod 0600 "$cfg"
  info "重启服务以应用新端口 ${newport}…"
  systemctl restart "$SERVICE_NAME" >/dev/null 2>&1 || true
  if health_check "$newport" 30; then
    rm -f "$bak"
    local oldsite newsite
    oldsite="$(info_get SITE_URL || true)"
    if [ -n "$oldsite" ]; then
      newsite="$(printf '%s' "$oldsite" | sed -E "s#(://[^/:]+)(:[0-9]+)?#\\1:${newport}#")"
      info_set PORT "$newport"
      info_set SITE_URL "$newsite"
    else
      info_set PORT "$newport"
    fi
    ok "端口已修改为 ${newport} 并立即生效。"
    say "  新访问地址：${newsite:-http://<服务器IP>:${newport}}"
    warn "反向代理用户请同步修改反代目标为 127.0.0.1:${newport}（或对应监听地址），否则前台将无法访问。"
    warn "如使用云服务器安全组或系统防火墙，请记得放行 TCP ${newport}（可在菜单选择 12 放行防火墙端口）。"
    return 0
  fi
  err "新端口健康检查失败，正在回滚到原端口 ${oldport}…"
  cp -p "$bak" "$cfg"
  rm -f "$bak"
  chown "${RUN_USER}:${RUN_GROUP}" "$cfg" 2>/dev/null || true
  chmod 0600 "$cfg"
  systemctl restart "$SERVICE_NAME" >/dev/null 2>&1 || true
  if health_check "$oldport" 30; then
    warn "已回滚到原端口 ${oldport}，服务正常运行。"
  else
    err "回滚后服务仍未通过健康检查，请执行 journalctl -u ${SERVICE_NAME} -n 80 --no-pager 排查。"
  fi
  return 1
}

# ==========================================================================
# 防火墙 / 更新脚本 / 修复服务 / 关于
# ==========================================================================
cmd_firewall() {
  require_root firewall
  local port input=""
  port="$(port_from_config)"
  printf '要放行的 TCP 端口（直接回车使用当前端口 %s）：' "$port"
  read -r input || true
  input="$(printf '%s' "$input" | tr -d '[:space:]')"
  [ -n "$input" ] && port="$input"
  case "$port" in
    ''|*[!0-9]*) err "端口必须是数字。"; return 1 ;;
  esac
  if [ "$port" -lt 1 ] || [ "$port" -gt 65535 ]; then
    err "端口需在 1–65535 之间。"
    return 1
  fi
  local opened=""
  if need_cmd ufw && ufw status 2>/dev/null | grep -qi "^Status: active"; then
    if ufw allow "${port}/tcp" >/dev/null 2>&1; then
      opened="ufw"
      ok "已在 ufw 中放行 TCP ${port}。"
    fi
  elif need_cmd firewall-cmd && need_cmd systemctl && systemctl is-active --quiet firewalld 2>/dev/null; then
    if firewall-cmd --permanent --add-port="${port}/tcp" >/dev/null 2>&1 && firewall-cmd --reload >/dev/null 2>&1; then
      opened="firewalld"
      ok "已在 firewalld 中放行 TCP ${port}。"
    fi
  fi
  if [ -z "$opened" ]; then
    warn "未检测到处于启用状态的 ufw 或 firewalld，无需脚本放行。"
    say "  如使用云服务器，请到云厂商控制台的安全组中放行 TCP ${port}。"
    say "  如使用 nftables/iptables，请手动放行，例如：iptables -I INPUT -p tcp --dport ${port} -j ACCEPT"
  else
    if is_installed; then info_set FIREWALL "$opened"; fi
    warn "云厂商安全组同样需要放行该端口，脚本无法代您修改云控制台。"
  fi
}

cmd_update_script() {
  require_root "更新管理脚本"
  local tmp
  tmp="$(mktemp)"
  info "正在拉取最新管理脚本（${RAW_BASE}/install.sh）…"
  if ! download_file "${RAW_BASE}/install.sh" "$tmp"; then
    rm -f "$tmp"
    err "下载管理脚本失败（如仓库地址有变，请手动更新 ${SELF_PATH}）。"
    return 1
  fi
  if ! grep -q "欢迎使用 Jotty 管理脚本" "$tmp" 2>/dev/null; then
    rm -f "$tmp"
    err "下载内容校验失败，未覆盖现有脚本。"
    return 1
  fi
  install -m 0755 "$tmp" "$SELF_PATH"
  rm -f "$tmp"
  ok "管理脚本已更新为最新版本：${SELF_PATH}"
  info "本次运行仍使用旧脚本逻辑，重新输入 jotty 即可使用新版本。"
}

cmd_repair_service() {
  require_root "安装/修复 systemd 服务"
  if [ ! -x "$BIN" ]; then
    err "未找到 ${BIN}，请先安装 Jotty。"
    return 1
  fi
  if ! ensure_systemd; then return 1; fi
  if ! id -u "$RUN_USER" >/dev/null 2>&1; then
    local nologin="/usr/sbin/nologin"
    [ -x "$nologin" ] || nologin="/bin/false"
    useradd --system --home-dir "$APP_DIR" --shell "$nologin" --user-group "$RUN_USER" >/dev/null 2>&1 || true
  fi
  mkdir -p "$DATA_DIR"
  chown -R "${RUN_USER}:${RUN_GROUP}" "$DATA_DIR" 2>/dev/null || true
  chmod 0700 "$DATA_DIR"
  write_service_file
  systemctl enable "$SERVICE_NAME" >/dev/null 2>&1 || true
  systemctl restart "$SERVICE_NAME" >/dev/null 2>&1 || true
  local port
  port="$(port_from_config)"
  if health_check "$port" 30; then
    ok "systemd 服务已安装/修复并启动成功（端口 ${port}）。"
  else
    err "服务已写入但健康检查未通过，请查看：journalctl -u ${SERVICE_NAME} -n 60 --no-pager"
    return 1
  fi
}

cmd_about() {
  say "${C_BOLD}Jotty (小记) · 碎片笔记站${C_RESET}"
  line
  say "  仓库：https://github.com/${REPO}"
  say "  管理脚本版本：v${SCRIPT_VERSION}"
  if [ -x "$BIN" ]; then
    say "  已安装程序版本：$("$BIN" version 2>/dev/null || echo unknown)"
  fi
  say "  运行环境：Go 单二进制 + SQLite（WAL），无运行时依赖"
  say "  安装目录：${APP_DIR}    数据目录：${DATA_DIR}"
  line
  say "  一键安装：curl -fsSL ${RAW_BASE}/install.sh | sudo bash"
  say "  管理菜单：安装后在任意目录输入 sudo jotty"
}

# ==========================================================================
# 交互菜单
# ==========================================================================
pause_menu() {
  printf '\n按回车返回菜单…'
  read -r _ || true
}

print_menu_header() {
  say "${C_CYAN}${C_BOLD}============================================================${C_RESET}"
  say "${C_CYAN}${C_BOLD}              欢迎使用 Jotty 管理脚本${C_RESET}"
  say "${C_CYAN}${C_BOLD}============================================================${C_RESET}"
  if [ -x "$BIN" ]; then
    local ver
    ver="$("$BIN" version 2>/dev/null || echo unknown)"
    say "  程序版本：${ver}    监听：$(config_listen)"
  fi
  say ""
}

main_menu() {
  IN_MENU=1
  while true; do
    if [ -t 1 ]; then clear 2>/dev/null || printf '\033[2J\033[H'; fi
    print_menu_header
    if is_installed; then
      say "${C_BOLD}基础功能：${C_RESET} 1 安装 Jotty   ${C_BOLD}2 更新 Jotty${C_RESET}   3 卸载 Jotty"
      say "${C_BOLD}服务管理：${C_RESET} 4 查看状态     5 查看/重置登录信息   6 启动   7 停止   8 重启"
      say "${C_BOLD}配置管理：${C_RESET} 9 备份数据    10 恢复数据     11 修改端口   12 放行防火墙端口"
      say "${C_BOLD}高级选项：${C_RESET} 13 更新管理脚本  14 安装/修复 systemd 服务  15 关于"
      say " 0 退出脚本"
    else
      say "  当前状态：${C_YELLOW}未安装${C_RESET}"
      say ""
      say "${C_BOLD}基础功能：${C_RESET} 1 安装 Jotty"
      say "${C_BOLD}高级选项：${C_RESET} 15 关于"
      say " 0 退出脚本"
    fi
    say ""
    local choice=""
    printf '请输入序号：'
    if ! read -r choice; then
      say ""
      exit 0
    fi
    choice="$(printf '%s' "$choice" | tr -d '[:space:]')"
    case "$choice" in
      "") continue ;;
      1) cmd_install; pause_menu ;;
      2) if is_installed; then cmd_update; pause_menu; else warn "尚未安装，请先选择 1 安装。"; pause_menu; fi ;;
      3) if is_installed; then cmd_uninstall; else warn "尚未安装。"; pause_menu; fi ;;
      4) cmd_status; pause_menu ;;
      5) if is_installed; then cmd_info; pause_menu; else warn "尚未安装。"; pause_menu; fi ;;
      6) cmd_service start; pause_menu ;;
      7) cmd_service stop; pause_menu ;;
      8) cmd_service restart; pause_menu ;;
      9) if is_installed; then cmd_backup; pause_menu; else warn "尚未安装。"; pause_menu; fi ;;
      10) if is_installed; then cmd_restore; pause_menu; else warn "尚未安装。"; pause_menu; fi ;;
      11) if is_installed; then cmd_change_port; pause_menu; else warn "尚未安装。"; pause_menu; fi ;;
      12) cmd_firewall; pause_menu ;;
      13) cmd_update_script; pause_menu ;;
      14) cmd_repair_service; pause_menu ;;
      15) cmd_about; pause_menu ;;
      0|q|Q|exit|quit) say "再见！"; exit 0 ;;
      *) continue ;;
    esac
  done
}

# ==========================================================================
# 入口
# ==========================================================================
main() {
  local cmd="${1:-}"
  case "$cmd" in
    "" )
      if [ "$(basename "$0" 2>/dev/null || echo bash)" = "jotty" ] || [ "$(basename "$0" 2>/dev/null || echo bash)" = "jotty.sh" ]; then
        main_menu
      else
        cmd_install
        local rc=$?
        exit $rc
      fi
      ;;
    install)   cmd_install ;;
    update|upgrade) cmd_update ;;
    uninstall|remove) cmd_uninstall ;;
    status)    cmd_status ;;
    info)      cmd_info ;;
    start)     cmd_service start ;;
    stop)      cmd_service stop ;;
    restart)   cmd_service restart ;;
    port)      cmd_change_port ;;
    backup)    cmd_backup ;;
    restore)   cmd_restore ;;
    firewall)  cmd_firewall ;;
    update-script) cmd_update_script ;;
    repair)    cmd_repair_service ;;
    about|version|-v|--version) cmd_about ;;
    menu)      main_menu ;;
    help|-h|--help) usage ;;
    *)
      err "未知子命令：${cmd}"
      usage
      exit 1
      ;;
  esac
}

main "$@"
