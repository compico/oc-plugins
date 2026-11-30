package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/compico/overlaycomposer/pkg/ocplugin"
)

func cat(id, name string) ocplugin.Category { return ocplugin.Category{ID: id, Name: name} }

func names(cs []ocplugin.Category) []string {
	out := []string{}
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

var catalog = []ocplugin.Category{
	cat("1", "Just Chatting"), cat("2", "Dark Souls III"), cat("3", "Grand Theft Auto V"), cat("4", "Minecraft"),
	cat("5", "Counter-Strike"), cat("6", "Dark Souls Remastered"), cat("7", "Elden Ring"), cat("8", "Dead by Daylight"),
}

func TestScoreTiers(t *testing.T) {
	cases := []struct {
		q, name  string
		min, max int
	}{
		{"dark souls iii", "Dark Souls III", 100, 100},
		{"dark", "Dark Souls III", 90, 90},
		{"souls dark", "Dark Souls III", 80, 80}, // слова в любом порядке
		{"ds", "Dark Souls III", 75, 75},         // аббревиатура
		{"gta", "Grand Theft Auto V", 75, 75},
		{"ds3", "Dark Souls 3", 75, 75}, // с цифрой
		{"darks", "Dark Souls III", 70, 70},
		{"souls", "Dark Souls III", 80, 80},  // начало слова
		{"ouls", "Dark Souls III", 60, 60},   // подстрока
		{"drksls", "Dark Souls III", 40, 40}, // подпоследовательность
		{"xyz", "Dark Souls III", 0, 0},
		{"", "Dark Souls III", 0, 0},
		{"dark", "", 0, 0},
		{"cs", "Counter-Strike", 75, 75}, // дефис — разделитель
	}
	for _, c := range cases {
		if got := score(c.q, c.name); got < c.min || got > c.max {
			t.Errorf("score(%q, %q) = %d, ожидали %d..%d", c.q, c.name, got, c.min, c.max)
		}
	}
	// подпоследовательность только от трёх букв: «dr» слишком шумно
	if got := score("sg", "Dark Souls III"); got != 0 {
		t.Errorf("короткая подпоследовательность не должна совпадать: %d", got)
	}
}

func TestRankAcronymFindsFromCatalog(t *testing.T) {
	got := names(Rank("ds", nil, nil, catalog))
	if len(got) < 2 || got[0] != "Dark Souls III" || got[1] != "Dark Souls Remastered" {
		t.Fatalf("ds: %v", got)
	}
	if got := names(Rank("gta", nil, nil, catalog)); len(got) != 1 || got[0] != "Grand Theft Auto V" {
		t.Fatalf("gta: %v", got)
	}
	if got := Rank("zzzzz", nil, nil, catalog); len(got) != 0 {
		t.Fatalf("ничего не подходит: %v", got)
	}
}

func TestRankKeepsTwitchResults(t *testing.T) {
	// Twitch нашёл по опечатке то, что локально не совпадает: не прячем, но ниже явных совпадений
	twitch := []ocplugin.Category{cat("9", "Hollow Knight")}
	got := names(Rank("hollw knigt", nil, twitch, catalog))
	if !reflect.DeepEqual(got, []string{"Hollow Knight"}) {
		t.Fatalf("%v", got)
	}
	got = names(Rank("dark", nil, []ocplugin.Category{cat("9", "Hollow Knight")}, catalog))
	if got[0] != "Dark Souls III" || got[len(got)-1] != "Hollow Knight" {
		t.Fatalf("совпадения по имени выше «подсказки Twitch»: %v", got)
	}
}

func TestRankRecentWinsTiesAndDedups(t *testing.T) {
	recent := []ocplugin.Category{cat("6", "Dark Souls Remastered")}
	got := Rank("dark", recent, []ocplugin.Category{cat("2", "Dark Souls III"), cat("6", "Dark Souls Remastered")}, catalog)
	if got[0].ID != "6" {
		t.Fatalf("недавняя первая: %v", names(got))
	}
	seen := map[string]bool{}
	for _, c := range got {
		if seen[c.ID] {
			t.Fatalf("дубликат %s: %v", c.ID, names(got))
		}
		seen[c.ID] = true
	}
	if len(Rank("a", nil, nil, catalog)) > suggestMax {
		t.Fatal("больше suggestMax")
	}
}

type fakeEnv struct {
	searches []string
	tops     int
	stored   [][]ocplugin.Category
	updates  []ocplugin.ChannelUpdate
	searchFn func(q string) ([]ocplugin.Category, error)
	now      time.Time
}

func setupEnv(t *testing.T) *fakeEnv {
	t.Helper()
	e := &fakeEnv{now: time.Now(), searchFn: func(string) ([]ocplugin.Category, error) { return nil, nil }}
	os, ot, ou, ol, ost, on := hostSearch, hostTop, hostUpdate, loadRecent, storeRecent, nowFunc
	t.Cleanup(func() { hostSearch, hostTop, hostUpdate, loadRecent, storeRecent, nowFunc = os, ot, ou, ol, ost, on })
	hostSearch = func(q string, _ int) ([]ocplugin.Category, error) {
		e.searches = append(e.searches, q)
		return e.searchFn(q)
	}
	hostTop = func(int) ([]ocplugin.Category, error) { e.tops++; return catalog, nil }
	hostUpdate = func(u ocplugin.ChannelUpdate) error { e.updates = append(e.updates, u); return nil }
	loadRecent = func() ([]ocplugin.Category, error) { return nil, nil }
	storeRecent = func(v []ocplugin.Category) error { e.stored = append(e.stored, v); return nil }
	nowFunc = func() time.Time { return e.now }
	return e
}

func TestSuggestSavesTwitchRequests(t *testing.T) {
	e := setupEnv(t)
	c := NewCatalog()
	// короткие запросы не идут в Twitch; топ загружается один раз
	for _, q := range []string{"", " ", "d", "ds"[:1]} {
		c.Suggest(q)
	}
	if len(e.searches) != 0 || e.tops != 1 {
		t.Fatalf("поисков %d, загрузок топа %d", len(e.searches), e.tops)
	}
	if got := names(c.Suggest("ds")); got[0] != "Dark Souls III" {
		t.Fatalf("аббревиатура по каталогу: %v", got)
	}
	if len(e.searches) != 1 || e.searches[0] != "ds" {
		t.Fatalf("поиск: %v", e.searches)
	}
	// тот же запрос (в другом написании) — без нового поиска
	c.Suggest("  DS ")
	if len(e.searches) != 1 {
		t.Fatalf("повторный поиск: %v", e.searches)
	}
	e.now = e.now.Add(queryTTL + time.Second)
	c.Suggest("ds")
	if len(e.searches) != 2 {
		t.Fatalf("после queryTTL поиск должен повториться: %v", e.searches)
	}
	e.now = e.now.Add(topTTL)
	c.Suggest("ds")
	if e.tops != 2 {
		t.Fatalf("топ обновляется раз в час: %d", e.tops)
	}
}

func TestSuggestSurvivesHostErrors(t *testing.T) {
	e := setupEnv(t)
	e.searchFn = func(string) ([]ocplugin.Category, error) { return nil, errors.New("rate limit exceeded") }
	got := NewCatalog().Suggest("dark")
	if len(got) != 2 || got[0].Name != "Dark Souls III" {
		t.Fatalf("при ошибке поиска остаётся каталог: %v", names(got))
	}
	hostTop = func(int) ([]ocplugin.Category, error) { return nil, errors.New("connect it again") }
	if got := NewCatalog().Suggest(""); got == nil || len(got) != 0 {
		t.Fatalf("без топа и недавних — пустой список, не null: %#v", got)
	}
}

func TestSuggestUsesTwitchAndLearnsFromIt(t *testing.T) {
	e := setupEnv(t)
	e.searchFn = func(q string) ([]ocplugin.Category, error) {
		if q == "hades" {
			return []ocplugin.Category{cat("20", "Hades"), cat("21", "Hades II")}, nil
		}
		return nil, nil
	}
	c := NewCatalog()
	if got := names(c.Suggest("hades")); !reflect.DeepEqual(got, []string{"Hades", "Hades II"}) {
		t.Fatalf("%v", got)
	}
	// найденное Twitch-ом попало в каталог: аббревиатура работает, даже если поиск в Twitch недоступен
	e.searchFn = func(string) ([]ocplugin.Category, error) { return nil, errors.New("rate limit exceeded") }
	if got := names(c.Suggest("hi")); len(got) == 0 || got[0] != "Hades II" {
		t.Fatalf("%v", got)
	}
}

func TestEmptyQueryShowsRecentThenTop(t *testing.T) {
	setupEnv(t)
	loadRecent = func() ([]ocplugin.Category, error) { return []ocplugin.Category{cat("7", "Elden Ring")}, nil }
	got := names(NewCatalog().Suggest(""))
	if len(got) != suggestMax || got[0] != "Elden Ring" || strings.Count(strings.Join(got, "|"), "Elden Ring") != 1 {
		t.Fatalf("%v", got)
	}
}

func TestUpdateStreamRemembersCategory(t *testing.T) {
	e := setupEnv(t)
	c := NewCatalog()
	title, id := "New", "490"
	if err := UpdateStream(c, StreamRequest{Title: &title, GameID: &id, GameName: " Dark Souls III "}); err != nil {
		t.Fatal(err)
	}
	if len(e.updates) != 1 || *e.updates[0].Title != "New" || *e.updates[0].GameID != "490" {
		t.Fatalf("%+v", e.updates)
	}
	if len(e.stored) != 1 || e.stored[0][0] != cat("490", "Dark Souls III") {
		t.Fatalf("недавние: %+v", e.stored)
	}
	// только название — недавние не трогаем; снятие категории не запоминаем
	zero := "0"
	if err := UpdateStream(c, StreamRequest{Title: &title}); err != nil || len(e.stored) != 1 {
		t.Fatalf("%v %d", err, len(e.stored))
	}
	if err := UpdateStream(c, StreamRequest{GameID: &zero, GameName: "x"}); err != nil || len(e.stored) != 1 {
		t.Fatalf("%v %d", err, len(e.stored))
	}
	if err := UpdateStream(c, StreamRequest{}); !errors.Is(err, errNothing) {
		t.Fatalf("пустой запрос: %v", err)
	}
	// ошибка хоста — не запоминаем и отдаём как есть
	hostUpdate = func(ocplugin.ChannelUpdate) error { return errors.New("connect it again") }
	if err := UpdateStream(c, StreamRequest{GameID: &id, GameName: "Y"}); err == nil || err.Error() != "connect it again" || len(e.stored) != 1 {
		t.Fatalf("%v %d", err, len(e.stored))
	}
}

func TestRecentIsBoundedAndDeduped(t *testing.T) {
	e := setupEnv(t)
	c := NewCatalog()
	for i := 0; i < recentMax+5; i++ {
		c.remember(cat(string(rune('a'+i)), "G"))
	}
	c.remember(cat("c", "G")) // повтор переезжает наверх
	last := e.stored[len(e.stored)-1]
	if len(last) != recentMax || last[0].ID != "c" {
		t.Fatalf("%d %v", len(last), last[0])
	}
	seen := map[string]bool{}
	for _, r := range last {
		if seen[r.ID] {
			t.Fatalf("дубликат %s", r.ID)
		}
		seen[r.ID] = true
	}
}
