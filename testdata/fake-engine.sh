#!/bin/sh
# 假的 AI 工具，測試用，不花任何 AI 用量。
# 從提示裡找出任務編號，照 $FAKE_DIR 裡的劇本檔印出輸出：
#   $FAKE_DIR/T0001        這個任務要印的內容（找不到就用 default）
#   $FAKE_DIR/T0001.sleep  先睡幾秒
#   $FAKE_DIR/T0001.touch  在目前資料夾建立這個檔名，模擬改了檔案
#   $FAKE_DIR/T0001.exit   用這個代碼結束，模擬當掉
prompt=$(cat)
if [ -z "$prompt" ]; then prompt="$*"; fi
id=$(printf '%s' "$prompt" | grep -o '這次的任務 T[0-9]*' | head -1 | sed 's/這次的任務 //')
echo "假成員收到 $id"
[ -f "$FAKE_DIR/$id.sleep" ] && sleep "$(cat "$FAKE_DIR/$id.sleep")"
[ -f "$FAKE_DIR/$id.touch" ] && touch "$(cat "$FAKE_DIR/$id.touch")"
if [ -f "$FAKE_DIR/$id" ]; then cat "$FAKE_DIR/$id"; elif [ -f "$FAKE_DIR/default" ]; then cat "$FAKE_DIR/default"; fi
[ -f "$FAKE_DIR/$id.exit" ] && exit "$(cat "$FAKE_DIR/$id.exit")"
exit 0
