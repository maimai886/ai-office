package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/engine"
	"github.com/maimai886/ai-office/internal/events"
	"github.com/maimai886/ai-office/internal/report"
	"github.com/maimai886/ai-office/internal/roster"
)

// fromStart 是游標空白時用的起點，比任何訊息編號都小，代表從頭讀。
const fromStart = "00010101-0000"

// Say 寫一則聊天，寫入失敗只記在事件紀錄，不中斷。
func (r *Runner) Say(from, text, replyTo, task, kind string) {
	r.say(from, text, replyTo, task, kind)
}

func (r *Runner) say(from, text, replyTo, task, kind string) (chat.Message, bool) {
	m, err := chat.Append(r.C.Chat(), chat.Message{From: from, Text: text, ReplyTo: replyTo, Task: task, Kind: kind}, r.Now())
	if err != nil {
		events.Append(r.C.Log(), events.Event{Task: task, Role: from, Kind: "chat-error", Text: "聊天室寫入失敗：" + err.Error()})
		return m, false
	}
	return m, true
}

func (r *Runner) seenPath() string { return filepath.Join(r.C.Log(), "chat-seen.txt") }

func (r *Runner) saveSeenLocked() {
	os.MkdirAll(r.C.Log(), 0o755)
	os.WriteFile(r.seenPath(), []byte(r.chatSeen+"\n"), 0o644)
}

// seedSeenLocked 把游標放在目前最新的一則，之前的訊息都不處理。
func (r *Runner) seedSeenLocked() {
	r.chatSeen = ""
	if recent, _ := chat.Recent(r.C.Chat(), 1); len(recent) > 0 {
		r.chatSeen = recent[0].ID
	}
	r.saveSeenLocked()
}

// newMessagesLocked 讀游標之後的新訊息。
// 第一次啟動還沒有游標檔時從頭讀，使用者在第一次 office run 之前寫的訊息也會處理；
// 游標壞掉時才重設到最新一則，不回傳舊訊息。
func (r *Runner) newMessagesLocked() []chat.Message {
	if !r.chatLoaded {
		r.chatLoaded = true
		data, err := os.ReadFile(r.seenPath())
		if err == nil {
			r.chatSeen = strings.TrimSpace(string(data))
		} else {
			// 空白游標代表從頭讀，先存起來，之後的啟動照游標接著讀
			r.chatSeen = ""
			r.saveSeenLocked()
		}
	}
	from := r.chatSeen
	if from == "" {
		from = fromStart
	}
	msgs, err := chat.After(r.C.Chat(), from)
	if err != nil {
		events.Append(r.C.Log(), events.Event{Kind: "chat-error", Text: "聊天室游標壞掉，從最新一則重新開始：" + err.Error()})
		r.seedSeenLocked()
		return nil
	}
	return msgs
}

// dispatchChatLocked 看聊天室的新訊息，被 @ 的同事各開一個聊天回覆任務。回傳加上新任務的清單。
func (r *Runner) dispatchChatLocked(tasks []*board.Task) []*board.Task {
	msgs := r.newMessagesLocked()
	if len(msgs) == 0 {
		return tasks
	}
	names := hiredNames(r.C.Dir)
	limits := r.C.Cfg.Chat
	threads := map[string]string{}
	threadOf := func(id string) string {
		if th, ok := threads[id]; ok {
			return th
		}
		th := id
		if m, ok := chat.Get(r.C.Chat(), id); ok && m.Thread != "" {
			th = m.Thread
		}
		threads[id] = th
		return th
	}
	today := r.Now().Format("2006-01-02")
	for _, m := range msgs {
		r.chatSeen = m.ID
		if m.Kind != chat.KindChat || m.From == "system" {
			continue
		}
		thread := m.Thread
		if thread == "" {
			thread = m.ID
		}
		threads[m.ID] = thread
		for _, who := range chat.Mentions(m.Text, names) {
			if who == m.From {
				continue
			}
			inThread, inDay := 0, 0
			for _, t := range tasks {
				if t.Kind != board.KindChatReply {
					continue
				}
				if threadOf(t.ChatMsg) == thread {
					inThread++
				}
				if strings.HasPrefix(t.Created, today) {
					inDay++
				}
			}
			if m.From != "boss" && inThread >= limits.ThreadMax {
				r.capNoteLocked(m, thread, fmt.Sprintf("這串對話已達 %d 次上限，等老闆開口", limits.ThreadMax))
				continue
			}
			if inDay >= limits.DailyMax {
				r.capNoteLocked(m, thread, fmt.Sprintf("今天聊天次數已達 %d 次上限", limits.DailyMax))
				continue
			}
			nt := &board.Task{
				Kind: board.KindChatReply, Role: who, ChatMsg: m.ID,
				Title: "回覆聊天：" + firstRunes(m.Text, 30), Status: board.Todo, Round: 1,
				Created: r.stamp(), CreatedBy: m.From,
			}
			if err := board.Create(r.C.Board(), nt); err != nil {
				r.event(nt, "error", "無法建立聊天回覆任務："+err.Error())
				continue
			}
			tasks = append(tasks, nt)
			r.event(nt, "new", fmt.Sprintf("%s 在聊天室被 %s 叫到", who, m.From))
		}
	}
	r.saveSeenLocked()
	return tasks
}

// capNoteLocked 同一串對話的同一種上限只說一次，重啟後也查聊天室避免重複。
func (r *Runner) capNoteLocked(m chat.Message, thread, text string) {
	key := thread + "|" + text
	if r.capNoted[key] {
		return
	}
	r.capNoted[key] = true
	msgs, _ := chat.Thread(r.C.Chat(), thread)
	for _, old := range msgs {
		if old.Kind == chat.KindSystem && old.Text == text {
			return
		}
	}
	r.Say("system", text, m.ID, "", chat.KindSystem)
}

func firstRunes(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if rs := []rune(s); len(rs) > n {
		return string(rs[:n]) + "…"
	}
	return s
}

// chatPrompt 組聊天回覆的提示：這串對話到被叫的那則為止，加上最近 30 則。
func (r *Runner) chatPrompt(t *board.Task, role *roster.Role, colleagues []string) string {
	dir := r.C.Chat()
	msg, ok := chat.Get(dir, t.ChatMsg)
	if !ok {
		msg = chat.Message{ID: t.ChatMsg, Thread: t.ChatMsg}
	}
	all, _ := chat.Thread(dir, msg.Thread)
	var thread []chat.Message
	for _, m := range all {
		if m.ID <= msg.ID {
			thread = append(thread, m)
		}
	}
	if len(thread) == 0 || thread[len(thread)-1].ID != msg.ID {
		thread = append(thread, msg)
	}
	recent, _ := chat.Recent(dir, 30)
	return engine.BuildChatPrompt(role, r.C.Rules(), thread, recent, colleagues)
}

// finishChatLocked 聊天回覆結束：有回覆就貼回聊天室，沒有就說一聲。
func (r *Runner) finishChatLocked(t *board.Task, role *roster.Role, out string) {
	if text, ok := report.ParseChat(out); ok && text != "" {
		r.Say(t.Role, text, t.ChatMsg, "", chat.KindChat)
		t.Status, t.Report = board.Done, text
	} else {
		r.Say("system", role.Title+"沒有回應", t.ChatMsg, "", chat.KindSystem)
		t.Status, t.Report = board.Failed, "沒有回覆區塊。\n\n最後的輸出：\n"+report.Tail(out, 50)
	}
	r.save(t)
	r.event(t, t.Status, t.Title)
}
