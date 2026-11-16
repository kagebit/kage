package guard

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/kagebit/kage/internal/notify/telegram"
)

func msg(id int64, chat, from int64, text string) telegram.Update {
	return telegram.Update{UpdateID: id, Message: &telegram.Message{Chat: telegram.Chat{ID: chat}, From: &telegram.User{ID: from}, Text: text}}
}

func TestPairAcceptsOnlyTheRightCodeInAPrivateChat(t *testing.T) {
	bot := &fakeBot{updates: make(chan []telegram.Update, 3)}
	bot.updates <- []telegram.Update{
		msg(1, 111, 111, "/start 000000"),  // wrong code
		msg(2, -500, 222, "/start 123456"), // right code in a group
		msg(3, 333, 333, "hello"),
	}
	bot.updates <- []telegram.Update{msg(4, 444, 444, "/start 123456")}
	chat, err := WaitForPair(context.Background(), bot, "123456", time.Second)
	if err != nil || chat != 444 {
		t.Fatalf("chat %d err %v", chat, err)
	}
}

func TestPairTimesOut(t *testing.T) {
	bot := &fakeBot{updates: make(chan []telegram.Update)}
	if _, err := WaitForPair(context.Background(), bot, "123456", 20*time.Millisecond); !errors.Is(err, ErrPairTimeout) {
		t.Fatalf("got %v", err)
	}
}

func TestCodesAndKeys(t *testing.T) {
	code, err := PairCode()
	if err != nil || !regexp.MustCompile(`^\d{6}$`).MatchString(code) {
		t.Fatalf("%q %v", code, err)
	}
	key, err := NewButtonKey()
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(key) {
		t.Fatalf("%q %v", key, err)
	}
}

func TestPairStopsAfterTooManyWrongCodes(t *testing.T) {
	bot := &fakeBot{updates: make(chan []telegram.Update, 1)}
	var ups []telegram.Update
	for i := 0; i < maxWrongCodes; i++ {
		ups = append(ups, msg(int64(i+1), 900, 900, "/start 11111"+string(rune('0'+i))))
	}
	bot.updates <- ups
	if _, err := WaitForPair(context.Background(), bot, "123456", time.Second); !errors.Is(err, ErrTooManyCodes) {
		t.Fatalf("got %v", err)
	}
}
