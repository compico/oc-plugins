package main

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/compico/overlaycomposer/pkg/ocplugin"
)

// Сообщение стримера из чата Dashboard: POST /send {text}. Хост пишет от имени аккаунта стримера (право chat.sendAsStreamer),
// канал и аккаунт плагин выбрать не может. Текст проверяем здесь, чтобы ошибку увидел виджет, а не только лог OC.

// SendRequest — тело запроса.
type SendRequest struct {
	Text string `json:"text"`
}

// sendMaxRunes — предел длины сообщения Twitch (хост проверяет то же).
const sendMaxRunes = 300

var errBadText = errors.New("message must be 1 to 300 characters")

// hostSayAsStreamer подменяется в тестах.
var hostSayAsStreamer = ocplugin.SayAsStreamer

// Send проверяет текст и отправляет его от имени стримера.
func Send(r SendRequest) error {
	t := strings.TrimSpace(r.Text)
	if t == "" || utf8.RuneCountInString(t) > sendMaxRunes {
		return errBadText
	}
	return hostSayAsStreamer(t)
}
