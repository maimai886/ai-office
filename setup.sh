#!/bin/bash
# AI 辦公室安裝：複製到執行位置、加上自動回報、設成開機自動啟動、打開網頁。
# 移除：bash setup.sh --remove
#
# 為什麼要複製：macOS 不准開機自動啟動的背景程式讀寫「桌面」資料夾，
# 所以程式碼放在這個 repo 管理，實際執行的那份放在 ~/Library/Application Support/ai-office。
set -e
SRC="$(cd "$(dirname "$0")" && pwd)"
RUN="$HOME/Library/Application Support/ai-office"
PLIST="$HOME/Library/LaunchAgents/com.mai.ai-office.plist"

if [ "$1" = "--remove" ]; then
  /usr/bin/python3 "$SRC/install_hooks.py" --remove
  launchctl bootout "gui/$(id -u)/com.mai.ai-office" 2>/dev/null || true
  rm -f "$PLIST"
  echo "已移除：自動回報、開機自動啟動（紀錄還留在 $RUN，要清就刪那個資料夾）"
  exit 0
fi

mkdir -p "$RUN/hooks" "$RUN/web" "$RUN/data" "$RUN/logs"
cp "$SRC/server.py" "$SRC/install_hooks.py" "$RUN/"
cp "$SRC/hooks/report.py" "$RUN/hooks/"
cp "$SRC/web/index.html" "$RUN/web/"

kill $(lsof -tiTCP:8790 -sTCP:LISTEN) 2>/dev/null || true
/usr/bin/python3 "$RUN/install_hooks.py"

cat > "$PLIST" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key><string>com.mai.ai-office</string>
    <key>ProgramArguments</key>
    <array><string>/usr/bin/python3</string><string>$RUN/server.py</string></array>
    <key>WorkingDirectory</key><string>$RUN</string>
    <key>RunAtLoad</key><true/>
    <key>KeepAlive</key><true/>
    <key>StandardOutPath</key><string>$RUN/logs/server.log</string>
    <key>StandardErrorPath</key><string>$RUN/logs/server.log</string>
</dict>
</plist>
EOF
launchctl bootout "gui/$(id -u)/com.mai.ai-office" 2>/dev/null || true
launchctl bootstrap "gui/$(id -u)" "$PLIST"
sleep 2
curl -s -o /dev/null -w "辦公室網頁 HTTP %{http_code}\n" http://127.0.0.1:8790/
open http://127.0.0.1:8790/
echo "完成。之後新開的 Claude 對話都會出現在辦公室。"
