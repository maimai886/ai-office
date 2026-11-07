#!/usr/bin/python3
"""把 AI 辦公室的自動回報加進 ~/.claude/settings.json（加 --remove 則拿掉）。

改之前會先備份成 settings.json.bak-ai-office。重複執行不會加兩次。
"""
import json
import os
import shlex
import shutil
import sys

SETTINGS = os.path.expanduser("~/.claude/settings.json")
REPORT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "hooks", "report.py")
EVENTS = ["SessionStart", "UserPromptSubmit", "PreToolUse", "PostToolUse",
          "Notification", "Stop", "SubagentStop", "SessionEnd"]


def ours(entry):
    return any("ai-office/hooks/report.py" in h.get("command", "") for h in entry.get("hooks", []))


def main():
    remove = "--remove" in sys.argv
    settings = json.load(open(SETTINGS)) if os.path.exists(SETTINGS) else {}
    shutil.copy(SETTINGS, SETTINGS + ".bak-ai-office") if os.path.exists(SETTINGS) else None
    hooks = settings.setdefault("hooks", {})
    for ev in EVENTS:
        entries = [e for e in hooks.get(ev, []) if not ours(e)]
        if not remove:
            entry = {"hooks": [{"type": "command", "command": "/usr/bin/python3 " + shlex.quote(REPORT), "timeout": 3}]}
            if ev in ("PreToolUse", "PostToolUse"):
                entry["matcher"] = "*"
            entries.append(entry)
        if entries:
            hooks[ev] = entries
        else:
            hooks.pop(ev, None)
    if not hooks:
        settings.pop("hooks", None)
    with open(SETTINGS, "w") as f:
        json.dump(settings, f, ensure_ascii=False, indent=2)
    print("已拿掉 AI 辦公室的自動回報" if remove else "已加上 AI 辦公室的自動回報，重開 Claude 對話後生效")


if __name__ == "__main__":
    main()
