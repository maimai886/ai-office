#!/bin/sh
# 安裝 AI Office 的 office 指令到 ~/.local/bin（可用 INSTALL_DIR 改位置）。
set -eu

REPO="${REPO:-maimai886/ai-office}"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  darwin|linux) ;;
  *) echo "不支援的系統：$os（目前只支援 macOS 與 Linux）" >&2; exit 1 ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "不支援的 CPU：$arch" >&2; exit 1 ;;
esac

url="https://github.com/$REPO/releases/latest/download/office_${os}_${arch}.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "下載 $url"
curl -fsSL "$url" -o "$tmp/office.tar.gz"
tar -xzf "$tmp/office.tar.gz" -C "$tmp"

mkdir -p "$INSTALL_DIR"
mv "$tmp/office" "$INSTALL_DIR/office"
chmod +x "$INSTALL_DIR/office"

echo "已安裝：$INSTALL_DIR/office"
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) echo "提醒：$INSTALL_DIR 不在 PATH，請把這行加進 ~/.zshrc 或 ~/.bashrc："
     echo "  export PATH=\"$INSTALL_DIR:\$PATH\"" ;;
esac
"$INSTALL_DIR/office" --version || true
