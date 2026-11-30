package main

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/compico/overlaycomposer/pkg/ocplugin"
)

// Настройка стрима из Dashboard: название и категория канала (право twitch.channel).
//
// Поиск категорий. Twitch ищет по началу слов и терпим к опечаткам, но аббревиатур («ds» → Dark Souls) не понимает. Поэтому
// плагин ранжирует сам по каталогу: топ-100 категорий (хост кэширует их на час), недавно выбранные (хранятся в плагине) и всё,
// что уже вернул поиск Twitch. Результаты самого Twitch остаются в списке всегда: если он нашёл (опечатка), мы это не прячем.
// Запросы в Twitch экономим: только от двух символов, один и тот же запрос — не чаще раза в queryTTL (хост ещё и кэширует).

const (
	suggestMax    = 8               // сколько подсказок отдаём
	recentMax     = 20              // сколько недавних категорий помним
	knownMax      = 500             // сколько категорий из поиска держим в памяти
	queryTTL      = 5 * time.Minute // не повторяем один и тот же поиск в Twitch чаще
	topTTL        = time.Hour       // топ-100 обновляем не чаще раза в час (у хоста свой кэш)
	keyRecent     = "recent-categories"
	minTwitchRune = 2
)

var errNothing = errors.New("nothing to change")

// Хост-операции подменяются в тестах.
var (
	hostGetChannel = ocplugin.GetChannel
	hostUpdate     = ocplugin.UpdateChannel
	hostSearch     = ocplugin.SearchCategories
	hostTop        = ocplugin.TopCategories
	loadRecent     = func() ([]ocplugin.Category, error) {
		v, _, err := ocplugin.Load[[]ocplugin.Category](keyRecent)
		return v, err
	}
	storeRecent = func(v []ocplugin.Category) error { return ocplugin.Store(keyRecent, v) }
	nowFunc     = time.Now
)

// Catalog — категории, из которых плагин подбирает подсказки.
type Catalog struct {
	mu       sync.Mutex
	recent   []ocplugin.Category
	top      []ocplugin.Category
	topAt    time.Time
	known    map[string]ocplugin.Category // id → категория: всё, что уже вернул поиск
	searched map[string]searchEntry       // нормализованный запрос → ответ Twitch и время
	loaded   bool
}

func NewCatalog() *Catalog {
	return &Catalog{known: map[string]ocplugin.Category{}, searched: map[string]searchEntry{}}
}

// ---- нормализация и оценка ----

// words делит название или запрос на слова: буквы и цифры в нижнем регистре, остальное — разделители.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// initials — первые буквы слов названия («Grand Theft Auto V» → «gtav»).
func initials(ws []string) string {
	var b strings.Builder
	for _, w := range ws {
		r := []rune(w)
		b.WriteRune(r[0])
	}
	return b.String()
}

// isSubsequence — буквы запроса встречаются в строке по порядку («drksls» в «darksouls»).
func isSubsequence(q, s string) bool {
	qr := []rune(q)
	i := 0
	for _, r := range s {
		if i < len(qr) && r == qr[i] {
			i++
		}
	}
	return i == len(qr)
}

// prefixesAll — каждое слово запроса начинает какое-то (своё) слово названия, в любом порядке.
func prefixesAll(qw, nw []string) bool {
	used := make([]bool, len(nw))
outer:
	for _, q := range qw {
		for i, w := range nw {
			if !used[i] && strings.HasPrefix(w, q) {
				used[i] = true
				continue outer
			}
		}
		return false
	}
	return true
}

// score — насколько название подходит запросу: 0 — совсем нет. Чем выше, тем лучше.
func score(query string, name string) int {
	qw := words(query)
	if len(qw) == 0 {
		return 0
	}
	nw := words(name)
	if len(nw) == 0 {
		return 0
	}
	q := strings.Join(qw, " ")
	n := strings.Join(nw, " ")
	qc := strings.Join(qw, "") // запрос без пробелов: «ds» или «darksouls»
	nc := strings.Join(nw, "")
	switch {
	case q == n:
		return 100
	case strings.HasPrefix(n, q):
		return 90
	case prefixesAll(qw, nw):
		return 80
	case len(qw) == 1 && strings.HasPrefix(initials(nw), qc):
		return 75 // аббревиатура: «ds», «gta», «ds3»
	case strings.HasPrefix(nc, qc):
		return 70 // «darks» → «Dark Souls»
	case strings.Contains(n, q):
		return 60
	case len([]rune(qc)) >= 3 && isSubsequence(qc, nc):
		return 40
	}
	return 0
}

type scored struct {
	c     ocplugin.Category
	score int
	order int // порядок появления: недавние, поиск Twitch, топ — при равенстве побеждает ранний
}

// Rank выбирает подсказки к запросу. recent — недавние, twitch — ответ поиска Twitch (его порядок сохраняется как подсказка),
// pool — остальной каталог. Дубликаты (по id) схлопываются.
func Rank(query string, recent, twitch, pool []ocplugin.Category) []ocplugin.Category {
	seen := map[string]bool{}
	var all []scored
	add := func(list []ocplugin.Category, bonus int, floor int) {
		for _, c := range list {
			if c.ID == "" || c.Name == "" || seen[c.ID] {
				continue
			}
			seen[c.ID] = true
			s := score(query, c.Name)
			if s == 0 && floor == 0 {
				continue
			}
			if s == 0 {
				s = floor // Twitch счёл подходящим (опечатка, альтернативное название) — не прячем
			}
			all = append(all, scored{c: c, score: s + bonus, order: len(all)})
		}
	}
	add(recent, 5, 0)
	add(twitch, 0, 30)
	add(pool, 0, 0)
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].score != all[j].score {
			return all[i].score > all[j].score
		}
		return all[i].order < all[j].order
	})
	if len(all) > suggestMax {
		all = all[:suggestMax]
	}
	out := make([]ocplugin.Category, len(all))
	for i, s := range all {
		out[i] = s.c
	}
	return out
}

// ---- каталог ----

// firstOf — недавние, затем популярные (без повторов), всего не больше suggestMax: подсказки до ввода.
func firstOf(lists ...[]ocplugin.Category) []ocplugin.Category {
	out := []ocplugin.Category{}
	seen := map[string]bool{}
	for _, l := range lists {
		for _, c := range l {
			if c.ID == "" || c.Name == "" || seen[c.ID] || len(out) >= suggestMax {
				continue
			}
			seen[c.ID] = true
			out = append(out, c)
		}
	}
	return out
}

func (c *Catalog) loadRecentLocked() {
	if c.loaded {
		return
	}
	c.loaded = true
	if v, err := loadRecent(); err == nil {
		c.recent = v
	}
}

// remember запоминает выбранную категорию первой в «недавних».
func (c *Catalog) remember(cat ocplugin.Category) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadRecentLocked()
	list := []ocplugin.Category{cat}
	for _, r := range c.recent {
		if r.ID != cat.ID && len(list) < recentMax {
			list = append(list, r)
		}
	}
	c.recent = list
	if err := storeRecent(list); err != nil {
		ocplugin.Warn("не удалось сохранить недавние категории: " + err.Error())
	}
}

func (c *Catalog) topLocked() []ocplugin.Category {
	if c.top == nil || nowFunc().Sub(c.topAt) > topTTL {
		if v, err := hostTop(100); err == nil {
			c.top, c.topAt = v, nowFunc()
			if c.top == nil {
				c.top = []ocplugin.Category{}
			}
		} // при ошибке (нет прав, лимит) работаем с тем, что есть
	}
	return c.top
}

type searchEntry struct {
	at   time.Time
	list []ocplugin.Category
}

// searchLocked — поиск в Twitch с памятью: тот же запрос не чаще раза в queryTTL. Ошибка (лимит, нет связи, нет прав) —
// просто нет ответа Twitch: подсказки строятся по каталогу.
func (c *Catalog) searchLocked(q string) []ocplugin.Category {
	now := nowFunc()
	if e, ok := c.searched[q]; ok && now.Sub(e.at) < queryTTL {
		return e.list
	}
	list, err := hostSearch(q, 20)
	if err != nil {
		return nil
	}
	if len(c.searched) >= 100 {
		c.searched = map[string]searchEntry{}
	}
	c.searched[q] = searchEntry{at: now, list: list}
	if len(c.known) >= knownMax {
		c.known = map[string]ocplugin.Category{}
	}
	for _, cat := range list {
		c.known[cat.ID] = cat
	}
	return list
}

// Suggest отвечает на ввод пользователя. Пустой запрос — недавние и самые популярные.
func (c *Catalog) Suggest(query string) []ocplugin.Category {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadRecentLocked()
	top := c.topLocked()
	q := strings.Join(words(query), " ")
	if q == "" {
		return firstOf(c.recent, top)
	}
	var twitch []ocplugin.Category
	if utf8.RuneCountInString(q) >= minTwitchRune {
		twitch = c.searchLocked(q)
	}
	pool := make([]ocplugin.Category, 0, len(top)+len(c.known))
	pool = append(pool, top...)
	ids := make([]string, 0, len(c.known))
	for id := range c.known {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		pool = append(pool, c.known[id])
	}
	return Rank(q, c.recent, twitch, pool)
}

// ---- маршруты ----

// StreamRequest — тело POST /stream: что изменить (пустое — не менять). GameName нужен только для «недавних».
type StreamRequest struct {
	Title    *string `json:"title"`
	GameID   *string `json:"gameId"`
	GameName string  `json:"gameName"`
}

// UpdateStream меняет канал и запоминает выбранную категорию.
func UpdateStream(c *Catalog, r StreamRequest) error {
	if r.Title == nil && r.GameID == nil {
		return errNothing
	}
	if err := hostUpdate(ocplugin.ChannelUpdate{Title: r.Title, GameID: r.GameID}); err != nil {
		return err
	}
	if r.GameID != nil && *r.GameID != "0" && strings.TrimSpace(r.GameName) != "" {
		c.remember(ocplugin.Category{ID: *r.GameID, Name: strings.TrimSpace(r.GameName)})
	}
	return nil
}
