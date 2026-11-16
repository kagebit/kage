package guard

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// PairCode is the six-digit code shown in the terminal. Only someone who can read the
// terminal can pair a chat, even if others know the bot's name.
func PairCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

var ErrPairTimeout = errors.New("no /start message with the code arrived in time")

// ErrTooManyCodes stops pairing when someone keeps guessing codes.
var ErrTooManyCodes = errors.New("too many wrong codes were sent to the bot; pairing stopped, run it again")

const maxWrongCodes = 5

// WaitForPair long-polls until a private chat sends "/start <code>" and returns its ID.
// Messages from anyone else, or with another code, are skipped.
func WaitForPair(ctx context.Context, bot Bot, code string, within time.Duration) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	var offset int64
	wrong := 0
	for {
		ups, err := bot.GetUpdates(ctx, offset, 25*time.Second)
		if ctx.Err() != nil {
			return 0, ErrPairTimeout
		}
		if err != nil {
			return 0, err
		}
		for _, u := range ups {
			offset = u.UpdateID + 1
			m := u.Message
			if m == nil || m.From == nil || m.Chat.ID != m.From.ID { // private chats only: chat ID = user ID
				continue
			}
			text := strings.TrimSpace(m.Text)
			if text == "/start "+code {
				return m.Chat.ID, nil
			}
			if strings.HasPrefix(text, "/start ") {
				if wrong++; wrong >= maxWrongCodes {
					return 0, ErrTooManyCodes
				}
			}
		}
	}
}

// NewButtonKey returns 32 random bytes, hex encoded, for signing buttons.
func NewButtonKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", b), nil
}
