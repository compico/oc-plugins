package main

import (
	"fmt"
	"testing"

	"github.com/compico/overlaycomposer/pkg/ocplugin"
)

func TestEventsApply(t *testing.T) {
	var e Events
	if l := e.List(); l == nil || len(l) != 0 {
		t.Fatalf("пустая лента должна быть [], не nil: %#v", l)
	}
	if !e.Apply(ocplugin.ChannelEvent{Kind: ocplugin.ChannelFollow, ID: "f1", Login: "a"}) {
		t.Fatal("новое событие должно приниматься")
	}
	if e.Apply(ocplugin.ChannelEvent{Kind: ocplugin.ChannelFollow, ID: "f1", Login: "a"}) {
		t.Fatal("повтор по id не принимается")
	}
	if e.Apply(ocplugin.ChannelEvent{Kind: ocplugin.ChannelFollow}) || e.Apply(ocplugin.ChannelEvent{ID: "x"}) {
		t.Fatal("без id или вида событие не принимается")
	}
	if l := e.List(); len(l) != 1 || l[0].ID != "f1" {
		t.Fatalf("%+v", l)
	}
}

func TestEventsLimit(t *testing.T) {
	var e Events
	for i := 0; i < MaxEvents+10; i++ {
		e.Apply(ocplugin.ChannelEvent{Kind: ocplugin.ChannelCheer, ID: fmt.Sprint("c", i), Count: i})
	}
	l := e.List()
	if len(l) != MaxEvents || l[0].ID != "c10" || l[len(l)-1].ID != fmt.Sprint("c", MaxEvents+9) {
		t.Fatalf("осталось %d, первое %s", len(l), l[0].ID)
	}
	// список из List — копия
	l[0].ID = "changed"
	if e.List()[0].ID != "c10" {
		t.Fatal("List должен возвращать копию")
	}
}
