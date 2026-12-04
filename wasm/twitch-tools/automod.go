package main

import (
	"errors"

	"github.com/compico/overlaycomposer/pkg/ocplugin"
)

// topicAutoMod — топик событий для виджетов Dashboard: AutoModEvent (hold и update). Отдельно от topicChat: виджет для OBS
// подписан только на чат и задержанных сообщений не получает.
const topicAutoMod = "automod"

// AutoModRequest — решение стримера по задержанному сообщению: POST /automod.
type AutoModRequest struct {
	MessageID string `json:"messageId"`
	Action    string `json:"action"` // allow | deny
}

var (
	errBadHeldAction = errors.New(`action: "allow" or "deny"`)
	errNotHeld       = errors.New("this message is no longer waiting for a decision")
)

// Подменяются в тестах.
var (
	hostAllowHeld = ocplugin.AllowHeld
	hostDenyHeld  = ocplugin.DenyHeld
)

// Resolve выполняет решение: userId берётся из списка плагина, а не из запроса (виджет называет только сообщение). Если Twitch ответил
// ошибкой, сообщение остаётся в списке; если оно уже не ждёт решения (его решили в другом месте, время вышло) — приходит update и список очистится сам.
// При успехе возвращает синтетическое событие update для остальных открытых виджетов.
func (h *Held) Resolve(req AutoModRequest) (ocplugin.AutoModEvent, error) {
	if req.Action != "allow" && req.Action != "deny" {
		return ocplugin.AutoModEvent{}, errBadHeldAction
	}
	ev, ok := h.Get(req.MessageID)
	if !ok {
		return ocplugin.AutoModEvent{}, errNotHeld
	}
	var err error
	status := "approved"
	if req.Action == "allow" {
		err = hostAllowHeld(ev.MessageID, ev.UserID)
	} else {
		status = "denied"
		err = hostDenyHeld(ev.MessageID, ev.UserID)
	}
	if err != nil {
		return ocplugin.AutoModEvent{}, err
	}
	h.Remove(ev.MessageID)
	ev.Event, ev.Status = "update", status
	return ev, nil
}
