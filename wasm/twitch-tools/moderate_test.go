package main

import (
	"errors"
	"testing"

	"github.com/compico/overlaycomposer/pkg/ocplugin"
)

type modCall struct {
	op, id string
	sec    int
}

func withFakeHost(t *testing.T, fail error) *[]modCall {
	t.Helper()
	var calls []modCall
	od, ot, ob := hostDelete, hostTimeout, hostBan
	t.Cleanup(func() { hostDelete, hostTimeout, hostBan = od, ot, ob })
	hostDelete = func(id string) error { calls = append(calls, modCall{"delete", id, 0}); return fail }
	hostTimeout = func(uid string, sec int, _ string) error {
		calls = append(calls, modCall{"timeout", uid, sec})
		return fail
	}
	hostBan = func(uid, _ string) error { calls = append(calls, modCall{"ban", uid, 0}); return fail }
	return &calls
}

// Id сообщений в тестовой истории: читаются как роль автора.
const (
	viewerMsg   = "msg-viewer"   // обычный зритель
	modMsg      = "msg-mod"      // модератор канала
	streamerMsg = "msg-streamer" // стример
	noUserMsg   = "msg-no-user"  // сообщение без userId
)

func modHistory() *History {
	h := NewHistory(10)
	for _, m := range []ocplugin.ChatMessage{
		{ID: viewerMsg, UserID: "11", Login: "viewer"},
		{ID: modMsg, UserID: "22", Login: "mod", IsMod: true},
		{ID: streamerMsg, UserID: "33", Login: "streamer", IsBroadcaster: true},
		{ID: noUserMsg, Login: "nouser"},
	} {
		m := m
		h.Apply(ocplugin.ChatEvent{Event: "message", Message: &m})
	}
	return h
}

func TestModerateUsesUserFromHistory(t *testing.T) {
	calls := withFakeHost(t, nil)
	h := modHistory()
	for _, r := range []ModerateRequest{{Action: "delete", MessageID: viewerMsg}, {Action: "timeout", MessageID: viewerMsg, Seconds: 600}, {Action: "ban", MessageID: viewerMsg}} {
		if err := Moderate(h, r); err != nil {
			t.Fatalf("%+v: %v", r, err)
		}
	}
	want := []modCall{{"delete", viewerMsg, 0}, {"timeout", "11", 600}, {"ban", "11", 0}}
	if len(*calls) != 3 || (*calls)[0] != want[0] || (*calls)[1] != want[1] || (*calls)[2] != want[2] {
		t.Fatalf("вызовы: %+v", *calls)
	}
	// удалить сообщение модератора можно, наказать — нет
	if err := Moderate(h, ModerateRequest{Action: "delete", MessageID: modMsg}); err != nil {
		t.Fatal(err)
	}
}

func TestModerateRejectsBadRequests(t *testing.T) {
	calls := withFakeHost(t, nil)
	h := modHistory()
	bad := []ModerateRequest{
		{Action: "ban", MessageID: "nope"},                          // нет в истории
		{Action: "ban", MessageID: ""},                              // пустой id
		{Action: "timeout", MessageID: viewerMsg, Seconds: 61},      // не из набора
		{Action: "timeout", MessageID: viewerMsg, Seconds: 0},       //
		{Action: "timeout", MessageID: viewerMsg, Seconds: 1209600}, // слишком долго
		{Action: "ban", MessageID: modMsg},                          // модератор
		{Action: "timeout", MessageID: streamerMsg, Seconds: 60},    // стример
		{Action: "delete", MessageID: streamerMsg},                  // стример
		{Action: "ban", MessageID: noUserMsg},                       // нет userId
		{Action: "unban", MessageID: viewerMsg},                     // неизвестное действие
	}
	for _, r := range bad {
		err := Moderate(h, r)
		if err == nil || !isRequestError(err) {
			t.Fatalf("%+v: ожидалась ошибка запроса, получили %v", r, err)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("неверные запросы дошли до хоста: %+v", *calls)
	}
}

func TestModerateHostErrorIsNotRequestError(t *testing.T) {
	withFakeHost(t, errors.New("connect it again"))
	err := Moderate(modHistory(), ModerateRequest{Action: "ban", MessageID: viewerMsg})
	if err == nil || isRequestError(err) || err.Error() != "connect it again" {
		t.Fatalf("ошибка хоста должна дойти как есть: %v", err)
	}
}
