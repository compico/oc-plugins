package main

import (
	"errors"

	"github.com/compico/overlaycomposer/pkg/ocplugin"
)

// Модерация из виджета Dashboard: POST /moderate {action, messageId, seconds?}. Хост выполняет действие от имени стримера
// (право chat.moderate). Виджет называет только id сообщения: пользователя плагин берёт из своей истории, поэтому через
// этот маршрут нельзя наказать того, кого нет в чате, а длительность ограничена набором timeout-ов виджета.

// ModerateRequest — тело запроса.
type ModerateRequest struct {
	Action    string `json:"action"` // delete | timeout | ban
	MessageID string `json:"messageId"`
	Seconds   int    `json:"seconds"`
}

// timeoutChoices — допустимые длительности timeout (секунды): 1, 5, 10 и 30 минут.
var timeoutChoices = map[int]bool{60: true, 300: true, 600: true, 1800: true}

// Хост-операции подменяются в тестах.
var (
	hostDelete  = ocplugin.DeleteMessage
	hostTimeout = ocplugin.Timeout
	hostBan     = ocplugin.Ban
)

var (
	errNoMessage = errors.New("message not found: it is too old or already gone")
	errProtected = errors.New("this user cannot be timed out or banned here")
	errBadAction = errors.New("unknown action")
	errBadTime   = errors.New("timeout must be 1, 5, 10 or 30 minutes")
)

// Moderate проверяет запрос по истории и выполняет действие. Ошибки проверки — ErrBadRequest-класса (видны виджету как есть).
func Moderate(h *History, r ModerateRequest) error {
	m, ok := h.Find(r.MessageID)
	if !ok {
		return errNoMessage
	}
	reason := "via Overlay Composer"
	switch r.Action {
	case "delete":
		if m.IsBroadcaster {
			return errProtected
		}
		return hostDelete(m.ID)
	case "timeout":
		if !timeoutChoices[r.Seconds] {
			return errBadTime
		}
		if m.IsBroadcaster || m.IsMod || m.UserID == "" {
			return errProtected
		}
		return hostTimeout(m.UserID, r.Seconds, reason)
	case "ban":
		if m.IsBroadcaster || m.IsMod || m.UserID == "" {
			return errProtected
		}
		return hostBan(m.UserID, reason)
	}
	return errBadAction
}

// isRequestError — ошибка самого запроса (400), а не Twitch или хоста.
func isRequestError(err error) bool {
	return errors.Is(err, errNoMessage) || errors.Is(err, errProtected) || errors.Is(err, errBadAction) || errors.Is(err, errBadTime)
}
