package main

import (
	"sync"

	"github.com/compico/overlaycomposer/pkg/ocplugin"
)

// topicEvents — топик событий для виджета Dashboard «Stream events»: ChannelEvent (фоллоу, подписки, подарки, биты, рейды).
const topicEvents = "events"

// MaxEvents — сколько последних событий канала плагин помнит. Лента живёт в памяти: после перезапуска OC она пуста.
const MaxEvents = 100

// Events — последние события канала в порядке прихода (старые первыми).
type Events struct {
	mu   sync.Mutex
	list []ocplugin.ChannelEvent
}

// Apply запоминает событие. Возвращает false для события без id и для повтора (Twitch может доставить уведомление дважды):
// такое раздавать виджету не нужно.
func (e *Events) Apply(ev ocplugin.ChannelEvent) bool {
	if ev.ID == "" || ev.Kind == "" {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, x := range e.list {
		if x.ID == ev.ID {
			return false
		}
	}
	e.list = append(e.list, ev)
	if over := len(e.list) - MaxEvents; over > 0 {
		e.list = append([]ocplugin.ChannelEvent(nil), e.list[over:]...)
	}
	return true
}

// List — копия ленты, не nil (в JSON будет []).
func (e *Events) List() []ocplugin.ChannelEvent {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]ocplugin.ChannelEvent{}, e.list...)
}
