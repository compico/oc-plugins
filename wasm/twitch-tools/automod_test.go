package main

import (
	"errors"
	"testing"

	"github.com/compico/overlaycomposer/pkg/ocplugin"
)

func hold(id, user, text string) ocplugin.AutoModEvent {
	return ocplugin.AutoModEvent{Event: "hold", MessageID: id, UserID: user, Text: text, Reason: "automod"}
}

func TestHeldApply(t *testing.T) {
	var h Held
	if got := h.List(); got == nil || len(got) != 0 {
		t.Fatalf("пустой список должен быть не nil: %#v", got)
	}
	if !h.Apply(hold("m1", "7", "damn")) || !h.Apply(hold("m2", "8", "heck")) {
		t.Fatal("hold добавляет сообщение")
	}
	if h.Apply(ocplugin.AutoModEvent{Event: "hold"}) || h.Apply(ocplugin.AutoModEvent{Event: "other", MessageID: "m1"}) {
		t.Fatal("без id и чужие события игнорируются")
	}
	// повтор hold заменяет, а не дублирует
	h.Apply(hold("m1", "7", "damn again"))
	if l := h.List(); len(l) != 2 || l[0].Text != "damn again" || l[1].MessageID != "m2" {
		t.Fatalf("%+v", l)
	}
	if !h.Apply(ocplugin.AutoModEvent{Event: "update", MessageID: "m1", Status: "approved"}) {
		t.Fatal("update убирает сообщение")
	}
	if h.Apply(ocplugin.AutoModEvent{Event: "update", MessageID: "m1"}) {
		t.Fatal("повторный update ничего не меняет")
	}
	if l := h.List(); len(l) != 1 || l[0].MessageID != "m2" {
		t.Fatalf("%+v", l)
	}
	// список ограничен: самые старые вытесняются
	var big Held
	for i := 0; i < MaxHeld+5; i++ {
		big.Apply(hold(string(rune('a'+i%26))+string(rune('A'+i/26)), "1", "x"))
	}
	if l := big.List(); len(l) != MaxHeld {
		t.Fatalf("%d сообщений, ожидалось %d", len(l), MaxHeld)
	}
	if _, ok := big.Get("aA"); ok {
		t.Fatal("самое старое должно быть вытеснено")
	}
}

func TestHeldResolve(t *testing.T) {
	origA, origD := hostAllowHeld, hostDenyHeld
	t.Cleanup(func() { hostAllowHeld, hostDenyHeld = origA, origD })
	var calls []string
	hostAllowHeld = func(m, u string) error { calls = append(calls, "allow "+m+" "+u); return nil }
	hostDenyHeld = func(m, u string) error { calls = append(calls, "deny "+m+" "+u); return nil }

	var h Held
	h.Apply(hold("m1", "7", "damn"))
	h.Apply(hold("m2", "8", "heck"))

	ev, err := h.Resolve(AutoModRequest{MessageID: "m1", Action: "allow"})
	if err != nil || ev.Event != "update" || ev.Status != "approved" || ev.MessageID != "m1" || len(calls) != 1 || calls[0] != "allow m1 7" {
		t.Fatalf("%v %+v %v", err, ev, calls)
	}
	if _, ok := h.Get("m1"); ok {
		t.Fatal("после решения сообщение убирается")
	}
	if ev, err := h.Resolve(AutoModRequest{MessageID: "m2", Action: "deny"}); err != nil || ev.Status != "denied" || calls[1] != "deny m2 8" {
		t.Fatalf("%v %+v %v", err, ev, calls)
	}

	// неизвестное сообщение и неверное действие до хоста не доходят
	n := len(calls)
	if _, err := h.Resolve(AutoModRequest{MessageID: "m1", Action: "allow"}); !errors.Is(err, errNotHeld) {
		t.Fatalf("уже решённое сообщение: %v", err)
	}
	h.Apply(hold("m3", "9", "x"))
	if _, err := h.Resolve(AutoModRequest{MessageID: "m3", Action: "maybe"}); !errors.Is(err, errBadHeldAction) {
		t.Fatalf("неверное действие: %v", err)
	}
	if len(calls) != n {
		t.Fatalf("до хоста дошло лишнее: %v", calls)
	}

	// ошибка хоста: сообщение остаётся ждать решения, ошибка доходит как есть
	hostAllowHeld = func(string, string) error { return errors.New("rate limit exceeded") }
	if _, err := h.Resolve(AutoModRequest{MessageID: "m3", Action: "allow"}); err == nil || err.Error() != "rate limit exceeded" {
		t.Fatalf("%v", err)
	}
	if _, ok := h.Get("m3"); !ok {
		t.Fatal("при ошибке сообщение должно остаться в списке")
	}
}
