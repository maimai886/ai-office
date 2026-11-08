package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const tok = "123:SECRET"

func newTest(h http.HandlerFunc) (*Client, *httptest.Server) {
	srv := httptest.NewServer(h)
	return &Client{Token: tok, Base: srv.URL}, srv
}

func TestGetMe(t *testing.T) {
	c, srv := newTest(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/bot"+tok+"/getMe" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.Write([]byte(`{"ok":true,"result":{"id":9,"username":"mybot","first_name":"B"}}`))
	})
	defer srv.Close()
	u, err := c.GetMe(context.Background())
	if err != nil || u.ID != 9 || u.Username != "mybot" {
		t.Fatalf("u=%v err=%v", u, err)
	}
}

func TestGetUpdates帶offset與timeout(t *testing.T) {
	c, srv := newTest(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["offset"].(float64) != 7 || body["timeout"].(float64) != 30 {
			t.Errorf("body=%v", body)
		}
		w.Write([]byte(`{"ok":true,"result":[{"update_id":7,"message":{"message_id":1,"chat":{"id":3},"text":"hi"}}]}`))
	})
	defer srv.Close()
	ups, err := c.GetUpdates(context.Background(), 7, 30)
	if err != nil || len(ups) != 1 || ups[0].Message.Text != "hi" {
		t.Fatalf("ups=%v err=%v", ups, err)
	}
}

func TestSend長訊息切兩則(t *testing.T) {
	var texts []string
	c, srv := newTest(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text string `json:"text"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		texts = append(texts, body.Text)
		w.Write([]byte(`{"ok":true,"result":{"message_id":` + string(rune('0'+len(texts))) + `}}`))
	})
	defer srv.Close()
	long := strings.Repeat("好", 3000) + "\n" + strings.Repeat("好", 3000)
	id, err := c.Send(context.Background(), 1, long)
	if err != nil || id != 2 || len(texts) != 2 {
		t.Fatalf("id=%d n=%d err=%v", id, len(texts), err)
	}
	for _, x := range texts {
		if len([]rune(x)) > 4000 {
			t.Fatal("超過 4000")
		}
	}
	if strings.Join(texts, "") != strings.Replace(long, "\n", "", 0) && len(strings.Join(texts, "")) < len(long)-1 {
		t.Fatal("內容遺失")
	}
}

func TestOkFalse錯誤不含token(t *testing.T) {
	c, srv := newTest(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":false,"description":"bad chat"}`))
	})
	defer srv.Close()
	_, err := c.Send(context.Background(), 1, "x")
	if err == nil || !strings.Contains(err.Error(), "bad chat") || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("err=%v", err)
	}
}

func TestHTTP401回ErrUnauthorized(t *testing.T) {
	c, srv := newTest(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		w.Write([]byte(`{"ok":false,"description":"Unauthorized"}`))
	})
	defer srv.Close()
	_, err := c.GetMe(context.Background())
	if !errors.Is(err, ErrUnauthorized) || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("err=%v", err)
	}
}

func TestNon2xx與網路錯誤不含token(t *testing.T) {
	c, srv := newTest(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte("boom " + tok))
	})
	_, err := c.GetMe(context.Background())
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("err=%v", err)
	}
	srv.Close()
	_, err = c.GetMe(context.Background())
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("網路錯誤 %v", err)
	}
}

func TestHTTP404也當作token無效(t *testing.T) {
	c, srv := newTest(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		w.Write([]byte(`{"ok":false,"description":"Not Found"}`))
	})
	defer srv.Close()
	_, err := c.GetUpdates(context.Background(), 0, 0)
	if !errors.Is(err, ErrUnauthorized) || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("err=%v", err)
	}
}

func TestHTTP429帶RetryAfter(t *testing.T) {
	c, srv := newTest(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		w.Write([]byte(`{"ok":false,"description":"Too Many Requests: retry after 5","parameters":{"retry_after":5}}`))
	})
	defer srv.Close()
	_, err := c.GetUpdates(context.Background(), 0, 0)
	var re *RetryError
	if !errors.As(err, &re) || re.RetryAfter != 5*time.Second || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("err=%v", err)
	}
}
