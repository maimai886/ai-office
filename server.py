#!/usr/bin/python3
"""AI 辦公室伺服器：收 Claude Code 自動回報，記在 SQLite，提供辦公室網頁。

只用 Python 內建模組。只聽本機 127.0.0.1:8790，外面連不到。
紀錄只留 7 天。
"""
import json
import os
import sqlite3
import threading
import time
from datetime import datetime, timedelta
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HOST, PORT = "127.0.0.1", 8790
BASE = os.path.dirname(os.path.abspath(__file__))
DB_PATH = os.path.join(BASE, "data", "office.db")
PAGE = os.path.join(BASE, "web", "index.html")
KEEP_DAYS = 7

# 共用員工與內建子代理的中文名
AGENT_NAMES = {
    "researcher": "研究員",
    "reviewer": "審查員",
    "verifier": "驗證員",
    "tester": "測試員",
    "Explore": "探索員",
    "Plan": "規劃員",
    "general-purpose": "通用助手",
    "web-fetch": "讀網頁員",
    "fork": "分身",
}

lock = threading.Lock()


def now():
    return datetime.now().strftime("%Y-%m-%d %H:%M:%S")


def connect():
    os.makedirs(os.path.dirname(DB_PATH), exist_ok=True)
    db = sqlite3.connect(DB_PATH, check_same_thread=False)
    db.row_factory = sqlite3.Row
    db.executescript(
        """
        CREATE TABLE IF NOT EXISTS sessions (
            session_id TEXT PRIMARY KEY, cwd TEXT, project TEXT, area TEXT, sub TEXT,
            status TEXT, action TEXT, task TEXT, agents TEXT DEFAULT '[]',
            started_at TEXT, updated_at TEXT, ended_at TEXT
        );
        CREATE TABLE IF NOT EXISTS events (
            id INTEGER PRIMARY KEY AUTOINCREMENT, ts TEXT, session_id TEXT,
            project TEXT, area TEXT, kind TEXT, text TEXT
        );
        CREATE INDEX IF NOT EXISTS idx_events_ts ON events(ts);
        """
    )
    return db


db = connect()


def locate(cwd):
    """從工作資料夾判斷：哪一區（接案／個人／其他）、哪個專案、專案底下哪個子資料夾"""
    parts = (cwd or "").rstrip("/").split("/")
    for area_key, area_name in (("clients", "接案"), ("personal", "個人")):
        if area_key in parts:
            i = parts.index(area_key)
            if i + 1 < len(parts):
                return area_name, parts[i + 1], "/".join(parts[i + 2:])
    return "其他", parts[-1] if parts else "?", ""


def agent_name(agent_type):
    return AGENT_NAMES.get(agent_type, agent_type or "子代理")


def translate_notice(text):
    if "permission" in text:
        tool = text.split("use")[-1].strip() if "use" in text else ""
        return "要你允許使用 " + tool if tool else "要你允許一個動作"
    if "waiting for your input" in text:
        return "在等你回覆"
    return text


def log(row, kind, text):
    db.execute(
        "INSERT INTO events (ts, session_id, project, area, kind, text) VALUES (?, ?, ?, ?, ?, ?)",
        (now(), row["session_id"], row["project"], row["area"], kind, text),
    )


def handle(ev):
    sid = ev.get("session_id") or ""
    if not sid:
        return
    event = ev.get("event", "")
    area, project, sub = locate(ev.get("cwd", ""))
    with lock:
        cur = db.execute("SELECT * FROM sessions WHERE session_id = ?", (sid,)).fetchone()
        if cur is None:
            db.execute(
                "INSERT INTO sessions (session_id, cwd, project, area, sub, status, action, task, agents, started_at, updated_at)"
                " VALUES (?, ?, ?, ?, ?, 'idle', '開好了，等你交代', '', '[]', ?, ?)",
                (sid, ev.get("cwd", ""), project, area, sub, now(), now()),
            )
            cur = db.execute("SELECT * FROM sessions WHERE session_id = ?", (sid,)).fetchone()
            log(cur, "start", "上班了")
        s = dict(cur)
        agents = json.loads(s.get("agents") or "[]")
        text = ev.get("text") or ""
        tool = ev.get("tool") or ""

        if event == "SessionStart":
            s.update(status="idle", action="開好了，等你交代")
        elif event == "UserPromptSubmit":
            s.update(status="working", action="收到新任務", task=text)
            log(s, "task", "新任務：" + text)
        elif event == "PreToolUse":
            s.update(status="working", action=text)
            if tool in ("Task", "Agent"):
                name = agent_name(ev.get("agent_type"))
                agents.append({"id": ev.get("tool_use_id", ""), "type": ev.get("agent_type", ""), "name": name,
                               "desc": text.replace("派工：", ""), "background": bool(ev.get("background")), "since": now()})
                log(s, "dispatch", "派 {}：{}".format(name, text.replace("派工：", "")))
            elif tool in ("Edit", "Write", "MultiEdit", "NotebookEdit"):
                log(s, "edit", text)
        elif event == "PostToolUse":
            s.update(status="working")
            if tool in ("Task", "Agent") and not ev.get("background"):
                done = [a for a in agents if a.get("id") == ev.get("tool_use_id")]
                agents = [a for a in agents if a.get("id") != ev.get("tool_use_id")]
                if done:
                    s.update(action="{} 回報完了".format(done[0]["name"]))
                    log(s, "done", "{} 做完回報".format(done[0]["name"]))
        elif event == "SubagentStop":
            bg = [a for a in agents if a.get("background")]
            match = [a for a in bg if a.get("type") == ev.get("agent_type")] or bg
            if match:
                agents.remove(match[0])
                log(s, "done", "{} 做完回報".format(match[0]["name"]))
        elif event == "Notification":
            s.update(status="waiting", action=translate_notice(text))
            log(s, "waiting", translate_notice(text))
        elif event == "Stop":
            agents = [a for a in agents if a.get("background")]
            s.update(status="working" if agents else "waiting",
                     action="這一輪做完，等你回覆" if not agents else "等背景員工回報")
            log(s, "stop", "這一輪做完")
        elif event == "SessionEnd":
            s.update(status="ended", action="下班了", ended_at=now())
            agents = []
            log(s, "end", "下班了")

        db.execute(
            "UPDATE sessions SET cwd=?, project=?, area=?, sub=?, status=?, action=?, task=?, agents=?, updated_at=?, ended_at=? WHERE session_id=?",
            (ev.get("cwd") or s["cwd"], project, area, sub, s["status"], s["action"], s.get("task") or "",
             json.dumps(agents, ensure_ascii=False), now(), s.get("ended_at"), sid),
        )
        db.commit()


def state():
    day_ago = (datetime.now() - timedelta(hours=24)).strftime("%Y-%m-%d %H:%M:%S")
    two_hours = (datetime.now() - timedelta(hours=2)).strftime("%Y-%m-%d %H:%M:%S")
    with lock:
        sessions = [dict(r) for r in db.execute(
            "SELECT * FROM sessions WHERE (status != 'ended' AND updated_at > ?) OR ended_at > ? ORDER BY area, project, started_at",
            (day_ago, two_hours))]
        events = [dict(r) for r in db.execute(
            "SELECT * FROM events WHERE ts > ? ORDER BY id DESC LIMIT 80", (day_ago,))]
    for s in sessions:
        s["agents"] = json.loads(s.get("agents") or "[]")
    return {"now": now(), "sessions": sessions, "events": events}


def cleanup():
    cutoff = (datetime.now() - timedelta(days=KEEP_DAYS)).strftime("%Y-%m-%d %H:%M:%S")
    with lock:
        db.execute("DELETE FROM events WHERE ts < ?", (cutoff,))
        db.execute("DELETE FROM sessions WHERE updated_at < ?", (cutoff,))
        db.commit()


def cleanup_loop():
    while True:
        cleanup()
        time.sleep(3600)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send(self, code, body, ctype):
        data = body if isinstance(body, bytes) else body.encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_POST(self):
        if self.path != "/api/event":
            return self.send(404, "not found", "text/plain")
        try:
            length = int(self.headers.get("Content-Length") or 0)
            handle(json.loads(self.rfile.read(length) or b"{}"))
            self.send(200, '{"ok":true}', "application/json")
        except Exception as e:
            self.send(400, json.dumps({"ok": False, "error": str(e)}), "application/json")

    def do_GET(self):
        if self.path.startswith("/api/state"):
            return self.send(200, json.dumps(state(), ensure_ascii=False), "application/json; charset=utf-8")
        if self.path in ("/", "/index.html"):
            with open(PAGE, "rb") as f:
                return self.send(200, f.read(), "text/html; charset=utf-8")
        self.send(404, "not found", "text/plain")


if __name__ == "__main__":
    threading.Thread(target=cleanup_loop, daemon=True).start()
    ThreadingHTTPServer((HOST, PORT), Handler).serve_forever()
