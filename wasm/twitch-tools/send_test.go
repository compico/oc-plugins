package main

import (
	"errors"
	"strings"
	"testing"
)

func TestSend(t *testing.T) {
	var got []string
	orig := hostSayAsStreamer
	t.Cleanup(func() { hostSayAsStreamer = orig })
	hostSayAsStreamer = func(s string) error { got = append(got, s); return nil }

	if err := Send(SendRequest{Text: "  привет  "}); err != nil || len(got) != 1 || got[0] != "привет" {
		t.Fatalf("%v %q", err, got)
	}
	for _, s := range []string{"", "   ", strings.Repeat("я", sendMaxRunes+1)} {
		if err := Send(SendRequest{Text: s}); !errors.Is(err, errBadText) {
			t.Fatalf("%.10q: %v", s, err)
		}
	}
	if err := Send(SendRequest{Text: strings.Repeat("я", sendMaxRunes)}); err != nil {
		t.Fatalf("ровно предел: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("плохой текст не должен доходить до хоста: %d", len(got))
	}
	hostSayAsStreamer = func(string) error { return errors.New("rate limit exceeded") }
	if err := Send(SendRequest{Text: "x"}); err == nil || errors.Is(err, errBadText) {
		t.Fatalf("ошибка хоста должна проходить как есть: %v", err)
	}
}
