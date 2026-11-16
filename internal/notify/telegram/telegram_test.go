package telegram

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A made-up token of the right shape. Tests never talk to the real Telegram API.
const token = "123456:TEST-not-a-real-token"

type call struct {
	method string
	body   map[string]any
}

func server(t *testing.T, reply func(method string, body map[string]any) (int, string)) (*Client, *[]call) {
	t.Helper()
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefix := "/bot" + token + "/"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		method := strings.TrimPrefix(r.URL.Path, prefix)
		var body map[string]any
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		calls = append(calls, call{method, body})
		code, out := reply(method, body)
		w.WriteHeader(code)
		_, _ = io.WriteString(w, out)
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, Token: token, HTTP: srv.Client()}, &calls
}

func TestSendMessageWithButtons(t *testing.T) {
	c, calls := server(t, func(string, map[string]any) (int, string) {
		return 200, `{"ok":true,"result":{"message_id":77}}`
	})
	id, err := c.SendMessage(context.Background(), 42, "db :3306 is open", [][]Button{{{Text: "Stop", Data: "v1.st.x.y"}}})
	if err != nil || id != 77 {
		t.Fatalf("%d %v", id, err)
	}
	got := (*calls)[0]
	if got.method != "sendMessage" || got.body["chat_id"].(float64) != 42 || got.body["text"] != "db :3306 is open" {
		t.Fatalf("%+v", got)
	}
	kb := got.body["reply_markup"].(map[string]any)["inline_keyboard"].([]any)[0].([]any)[0].(map[string]any)
	if kb["text"] != "Stop" || kb["callback_data"] != "v1.st.x.y" {
		t.Fatalf("keyboard %+v", kb)
	}
}

func TestGetUpdatesLongPollsWithOffset(t *testing.T) {
	c, calls := server(t, func(string, map[string]any) (int, string) {
		return 200, `{"ok":true,"result":[
		  {"update_id":10,"message":{"message_id":1,"chat":{"id":42},"text":"/start 123456"}},
		  {"update_id":11,"callback_query":{"id":"cb1","data":"v1.st.a.b","from":{"id":42},"message":{"message_id":77,"chat":{"id":42}}}}]}`
	})
	ups, err := c.GetUpdates(context.Background(), 9, 50*time.Second)
	if err != nil || len(ups) != 2 {
		t.Fatalf("%+v %v", ups, err)
	}
	if (*calls)[0].body["offset"].(float64) != 9 || (*calls)[0].body["timeout"].(float64) != 50 {
		t.Fatalf("body %+v", (*calls)[0].body)
	}
	if ups[0].Message == nil || ups[0].Message.Chat.ID != 42 || ups[0].Message.Text != "/start 123456" {
		t.Fatalf("message %+v", ups[0])
	}
	cb := ups[1].CallbackQuery
	if cb == nil || cb.Data != "v1.st.a.b" || cb.Message.Chat.ID != 42 || cb.Message.MessageID != 77 {
		t.Fatalf("callback %+v", ups[1])
	}
}

func TestEditAnswerAndGetMe(t *testing.T) {
	c, calls := server(t, func(method string, _ map[string]any) (int, string) {
		if method == "getMe" {
			return 200, `{"ok":true,"result":{"id":1,"username":"kage_test_bot"}}`
		}
		return 200, `{"ok":true,"result":true}`
	})
	ctx := context.Background()
	name, err := c.GetMe(ctx)
	if err != nil || name != "kage_test_bot" {
		t.Fatalf("%q %v", name, err)
	}
	if err := c.EditMessage(ctx, 42, 77, "Stopped."); err != nil {
		t.Fatal(err)
	}
	if err := c.AnswerCallback(ctx, "cb1", "Done"); err != nil {
		t.Fatal(err)
	}
	if (*calls)[1].method != "editMessageText" || (*calls)[1].body["message_id"].(float64) != 77 {
		t.Fatalf("%+v", (*calls)[1])
	}
	// editing removes the buttons: an empty keyboard
	if kb := (*calls)[1].body["reply_markup"].(map[string]any)["inline_keyboard"].([]any); len(kb) != 0 {
		t.Fatalf("buttons left after edit: %v", kb)
	}
	if (*calls)[2].method != "answerCallbackQuery" || (*calls)[2].body["callback_query_id"] != "cb1" {
		t.Fatalf("%+v", (*calls)[2])
	}
}

func TestErrorsNeverContainTheToken(t *testing.T) {
	ctx := context.Background()
	// API refusal
	c, _ := server(t, func(string, map[string]any) (int, string) {
		return 401, `{"ok":false,"error_code":401,"description":"Unauthorized"}`
	})
	_, err := c.GetMe(ctx)
	if err == nil || strings.Contains(err.Error(), token) || !strings.Contains(err.Error(), "Unauthorized") {
		t.Fatalf("refusal error: %v", err)
	}
	// network failure: the URL, which carries the token, must not reach the message
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	c = &Client{BaseURL: srv.URL, Token: token, HTTP: &http.Client{Timeout: time.Second}}
	_, err = c.GetMe(ctx)
	if err == nil || strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "TEST-not") {
		t.Fatalf("network error leaked the token: %v", err)
	}
	// a response that is not JSON
	c, _ = server(t, func(string, map[string]any) (int, string) { return 200, "<html>" + token + "</html>" })
	_, err = c.GetMe(ctx)
	if err == nil || strings.Contains(err.Error(), token) {
		t.Fatalf("decode error leaked the token: %v", err)
	}
}

func TestOversizedResponsesAreRefused(t *testing.T) {
	c, _ := server(t, func(string, map[string]any) (int, string) {
		return 200, `{"ok":true,"result":"` + strings.Repeat("a", maxResponse) + `"}`
	})
	if _, err := c.GetMe(context.Background()); err == nil {
		t.Fatal("expected an error")
	}
}

func TestDefaultBaseURLIsTelegram(t *testing.T) {
	if (&Client{}).base() != "https://api.telegram.org" {
		t.Fatal("default API")
	}
}
