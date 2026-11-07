#!/usr/bin/python3
"""Claude Code 自動回報：每個 hook 事件整理成一句摘要，送到本機辦公室伺服器。

只送摘要（讀了哪個檔、跑什麼指令、叫了哪位員工），不送程式碼內容。
伺服器沒開或回報失敗都直接結束，不會卡住對話。
"""
import json
import os
import sys
import urllib.request

OFFICE_URL = "http://127.0.0.1:8790/api/event"

TOOL_VERBS = {
    "Read": "讀",
    "Edit": "改",
    "MultiEdit": "改",
    "Write": "寫",
    "NotebookEdit": "改",
}


def short(text, limit=60):
    text = " ".join(str(text or "").split())
    return text if len(text) <= limit else text[: limit - 1] + "…"


def describe_tool(name, tool_input):
    """把一次工具呼叫寫成給人看的一句話"""
    tool_input = tool_input or {}
    if name in TOOL_VERBS:
        path = tool_input.get("file_path") or tool_input.get("notebook_path") or ""
        return "{} {}".format(TOOL_VERBS[name], os.path.basename(path) or "檔案")
    if name == "Bash":
        return "跑指令：" + short(tool_input.get("description") or tool_input.get("command"), 50)
    if name in ("Grep", "Glob"):
        return "搜尋：" + short(tool_input.get("pattern"), 40)
    if name == "WebSearch":
        return "查網路：" + short(tool_input.get("query"), 40)
    if name == "WebFetch":
        return "讀網頁"
    if name in ("Task", "Agent"):
        return "派工：" + short(tool_input.get("description"), 40)
    if name == "TodoWrite":
        return "更新待辦清單"
    if name.startswith("mcp__"):
        return "用外部工具：" + name.split("__")[-1]
    return "用 " + name


def build(data):
    event = data.get("hook_event_name", "")
    tool = data.get("tool_name") or ""
    tool_input = data.get("tool_input") or {}
    out = {
        "event": event,
        "session_id": data.get("session_id", ""),
        "cwd": data.get("cwd") or os.getcwd(),
        "tool": tool,
        "tool_use_id": data.get("tool_use_id", ""),
        "text": "",
    }
    if event in ("PreToolUse", "PostToolUse"):
        out["text"] = describe_tool(tool, tool_input)
        if tool in ("Task", "Agent"):
            out["agent_type"] = tool_input.get("subagent_type") or "general-purpose"
            out["background"] = bool(tool_input.get("run_in_background"))
    elif event == "UserPromptSubmit":
        out["text"] = short(data.get("prompt"), 50)
    elif event == "Notification":
        out["text"] = short(data.get("message"), 60)
    elif event == "SessionStart":
        out["text"] = data.get("source", "")
    elif event == "SessionEnd":
        out["text"] = data.get("reason", "")
    elif event in ("SubagentStop", "SubagentStart"):
        out["agent_type"] = data.get("agent_type") or data.get("subagent_type") or ""
    return out


def main():
    try:
        data = json.loads(sys.stdin.read() or "{}")
        body = json.dumps(build(data), ensure_ascii=False).encode("utf-8")
        req = urllib.request.Request(OFFICE_URL, data=body, headers={"Content-Type": "application/json"})
        urllib.request.urlopen(req, timeout=0.8).read()
    except Exception:
        pass
    sys.exit(0)


if __name__ == "__main__":
    main()
