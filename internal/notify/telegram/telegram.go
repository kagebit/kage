// Package telegram is a minimal Bot API client: the five calls kage needs, over net/http,
// outgoing only (long polling, no webhook, no open port). It is the only package that
// knows the bot token, and no error it returns ever contains it (ADR 6).
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// maxResponse caps what kage reads from the API: a long poll returns at most 100 updates.
const maxResponse = 1 << 20

type Client struct {
	BaseURL string // empty: https://api.telegram.org (tests point it at httptest)
	Token   string
	HTTP    *http.Client
}

type Button struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

type Chat struct {
	ID int64 `json:"id"`
}

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type Message struct {
	MessageID int64  `json:"message_id"`
	Chat      Chat   `json:"chat"`
	From      *User  `json:"from"`
	Text      string `json:"text"`
}

type CallbackQuery struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *Message       `json:"message"`
	CallbackQuery *CallbackQuery `json:"callback_query"`
}

func (c *Client) base() string {
	if c.BaseURL == "" {
		return "https://api.telegram.org"
	}
	return strings.TrimRight(c.BaseURL, "/")
}

// call posts a JSON body to one method and decodes result into out.
func (c *Client) call(ctx context.Context, method string, body any, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+"/bot"+c.Token+"/"+method, bytes.NewReader(data))
	if err != nil {
		return c.fail(method, err)
	}
	req.Header.Set("Content-Type", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 70 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return c.fail(method, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return c.fail(method, err)
	}
	if len(raw) > maxResponse {
		return fmt.Errorf("telegram %s: response too large", method)
	}
	var env struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("telegram %s: unexpected response (HTTP %d)", method, resp.StatusCode)
	}
	if !env.OK {
		return fmt.Errorf("telegram %s: %s", method, c.scrub(env.Description))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(env.Result, out); err != nil {
		return fmt.Errorf("telegram %s: unexpected result", method)
	}
	return nil
}

// fail turns a transport error into one without the URL, which carries the token.
func (c *Client) fail(method string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("telegram %s: %w", method, err)
	}
	return fmt.Errorf("telegram %s: %s", method, c.scrub(err.Error()))
}

func (c *Client) scrub(s string) string {
	if c.Token == "" {
		return s
	}
	return strings.ReplaceAll(s, c.Token, "<token>")
}

// GetMe checks the token and returns the bot's username.
func (c *Client) GetMe(ctx context.Context) (string, error) {
	var u User
	err := c.call(ctx, "getMe", struct{}{}, &u)
	return u.Username, err
}

// GetUpdates long-polls for new messages and button presses after offset.
func (c *Client) GetUpdates(ctx context.Context, offset int64, wait time.Duration) ([]Update, error) {
	var ups []Update
	err := c.call(ctx, "getUpdates", map[string]any{
		"offset": offset, "timeout": int(wait.Seconds()), "allowed_updates": []string{"message", "callback_query"},
	}, &ups)
	return ups, err
}

func (c *Client) SendMessage(ctx context.Context, chat int64, text string, buttons [][]Button) (int64, error) {
	if buttons == nil {
		buttons = [][]Button{}
	}
	var m Message
	err := c.call(ctx, "sendMessage", map[string]any{
		"chat_id": chat, "text": text, "reply_markup": map[string]any{"inline_keyboard": buttons},
	}, &m)
	return m.MessageID, err
}

// EditMessage replaces a message's text and removes its buttons, so a used or expired
// button cannot be pressed again.
func (c *Client) EditMessage(ctx context.Context, chat, messageID int64, text string) error {
	return c.call(ctx, "editMessageText", map[string]any{
		"chat_id": chat, "message_id": messageID, "text": text, "reply_markup": map[string]any{"inline_keyboard": [][]Button{}},
	}, nil)
}

func (c *Client) AnswerCallback(ctx context.Context, id, text string) error {
	return c.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": id, "text": text}, nil)
}
