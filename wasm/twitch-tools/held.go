package main

import (
	"sync"

	"github.com/compico/overlaycomposer/pkg/ocplugin"
)

// MaxHeld — сколько задержанных AutoMod сообщений плагин помнит. Они ждут решения стримера, поэтому их немного; при переполнении
// самое старое вытесняется (Twitch всё равно сам сочтёт его просроченным).
const MaxHeld = 50

// Held — сообщения, которые AutoMod задержал и которые ждут решения. Хранятся отдельно от истории чата (History): это не чат,
// а очередь на проверку, и в виджет для OBS она не попадает.
type Held struct {
	mu   sync.Mutex
	list []ocplugin.AutoModEvent
}

// Apply учитывает событие: hold добавляет сообщение (повтор по messageId заменяет), update убирает его. Возвращает true, если список изменился.
func (h *Held) Apply(ev ocplugin.AutoModEvent) bool {
	if ev.MessageID == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	switch ev.Event {
	case "hold":
		for i := range h.list {
			if h.list[i].MessageID == ev.MessageID {
				h.list[i] = ev
				return true
			}
		}
		h.list = append(h.list, ev)
		if over := len(h.list) - MaxHeld; over > 0 {
			h.list = append([]ocplugin.AutoModEvent(nil), h.list[over:]...)
		}
		return true
	case "update":
		return h.removeLocked(ev.MessageID)
	}
	return false
}

func (h *Held) removeLocked(id string) bool {
	for i := range h.list {
		if h.list[i].MessageID == id {
			h.list = append(h.list[:i:i], h.list[i+1:]...)
			return true
		}
	}
	return false
}

// Get возвращает ожидающее сообщение по id.
func (h *Held) Get(id string) (ocplugin.AutoModEvent, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.list {
		if e.MessageID == id {
			return e, true
		}
	}
	return ocplugin.AutoModEvent{}, false
}

// Remove убирает сообщение из списка (после решения).
func (h *Held) Remove(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.removeLocked(id)
}

// List — копия списка в порядке прихода (старые первыми); не nil, чтобы в JSON был [].
func (h *Held) List() []ocplugin.AutoModEvent {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]ocplugin.AutoModEvent{}, h.list...)
}
