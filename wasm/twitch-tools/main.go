// Плагин «chat» — чат Twitch как автономный wasm-плагин: хранит последние сообщения на сервере и показывает их виджетом
// (в OBS и в Dashboard одинаково). Заменяет встроенный HTML-виджет twitch-chat.
//
// Чат читает сам OC (одно соединение с каналом по умолчанию из настроек OC) и присылает плагину события chat.message: message,
// delete, clear и status. Сообщения приходят с готовыми смайлами (parts: текст или смайл со ссылкой на картинку), поэтому плагин
// и виджет не считают позиции и не строят ссылки. Плагин ведёт историю и раздаёт события виджетам топиком chat; историю виджет
// берёт маршрутом GET /messages. Все настройки отображения — настройки виджета (у каждого источника свои), фильтры применяет виджет.
//
// Сборка: GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o chat.wasm .
package main

import (
	"errors"
	"fmt"

	"github.com/compico/overlaycomposer/pkg/ocplugin"
)

const version = "0.8.0"

// topicChat — топик событий для виджетов: ChatEvent как его прислал OC.
const topicChat = "chat"

// Config — настройки плагина.
type Config struct {
	HistorySize string `json:"historySize"`
}

var hist = NewHistory(DefaultHistory)

// held — задержанные AutoMod сообщения; не часть истории чата (см. held.go).
var held Held

// feed — последние события канала для виджета «Stream events» (см. events.go).
var feed Events

func init() {
	p := ocplugin.New(ocplugin.Meta{
		ID: "twitch-tools", Name: "Twitch tools", Version: version, Author: "compico",
		Description: "Всё для Twitch в одном плагине. Сейчас — виджет чата: ники, смайлы, шрифты, цвета и фон настраиваются в редакторе; чат читается на сервере и хранится в плагине, поэтому виден сразу после открытия. В Dashboard — тот же чат с модерацией (удалить сообщение, timeout, бан) и «Stream info»: название и категория стрима с быстрым поиском категорий, «Stream events»: фоллоу, подписки, подарки, биты и рейды. Новые возможности появятся здесь же.",
		Permissions: []string{ocplugin.PermChatRead, ocplugin.PermPublish, ocplugin.PermChatModerate, ocplugin.PermChannel, ocplugin.PermStorage, ocplugin.PermChatAsStreamer, ocplugin.PermChatAutoMod, ocplugin.PermTwitchEvents}, // events.publish: по нему виджет получает новые сообщения; chat.moderate — удаление, timeout и бан из Dashboard; twitch.channel — название и категория стрима; storage — недавние категории; chat.sendAsStreamer — сообщения от имени стримера из чата Dashboard; chat.automod — сообщения, задержанные AutoMod, и решения по ним; twitch.events — события канала (фоллоу, подписки, подарки, биты, рейды)
		Events: []ocplugin.EventDecl{{ID: topicChat, Name: "Chat events", Description: "Сообщения чата и их удаление: message, delete, clear, status"},
			{ID: topicAutoMod, Name: "AutoMod held messages", Description: "Сообщения, задержанные AutoMod (hold), и решения по ним (update); только для виджетов Dashboard"},
			{ID: topicEvents, Name: "Channel events", Description: "Фоллоу, подписки, подарки, биты и входящие рейды; только для виджетов Dashboard"}},
		Widgets: []ocplugin.Widget{{ID: "chat", Name: "Twitch chat", Entry: "index.html", Width: 480, Height: 600, Settings: widgetSettings(), Surfaces: []string{ocplugin.SurfaceOverlay}},
			// Dashboard: тот же код отображения (ui/chat.js) плюс меню модерации у сообщений; настроек нет — Dashboard их не передаёт.
			{ID: "chat-mod", Name: "Twitch chat (moderation)", Entry: "mod.html", Width: 480, Height: 600, Surfaces: []string{ocplugin.SurfaceDashboard}},
			// Dashboard: название и категория стрима.
			{ID: "stream", Name: "Stream info", Entry: "stream.html", Width: 480, Height: 220, Surfaces: []string{ocplugin.SurfaceDashboard}},
			// Dashboard: лента событий канала.
			{ID: "events", Name: "Stream events", Entry: "events.html", Width: 360, Height: 480, Surfaces: []string{ocplugin.SurfaceDashboard}},
		},
		ConfigSchema: map[string]any{
			"historySize": map[string]any{
				"type": "string", "title": "Сколько сообщений помнить",
				"description": fmt.Sprintf("Число от 1 до %d, по умолчанию %d. Столько последних сообщений виджет получает при открытии.", MaxHistory, DefaultHistory),
			},
		},
	})

	p.OnChatMessage(func(ev ocplugin.ChatEvent) {
		if hist.Apply(ev) {
			if err := ocplugin.Publish(topicChat, ev); err != nil {
				ocplugin.Warn("не удалось раздать событие чата: " + err.Error())
			}
		}
	})

	p.OnAutoMod(func(ev ocplugin.AutoModEvent) {
		if held.Apply(ev) {
			if err := ocplugin.Publish(topicAutoMod, ev); err != nil {
				ocplugin.Warn("не удалось раздать событие AutoMod: " + err.Error())
			}
		}
	})

	p.OnChannelEvent(func(ev ocplugin.ChannelEvent) {
		if feed.Apply(ev) {
			if err := ocplugin.Publish(topicEvents, ev); err != nil {
				ocplugin.Warn("не удалось раздать событие канала: " + err.Error())
			}
		}
	})

	p.OnInit(func() error {
		var cfg Config
		if err := p.Config(&cfg); err != nil {
			return err
		}
		hist.SetMax(ParseHistorySize(cfg.HistorySize))
		return nil
	})

	// Модерация из Dashboard: виджет называет только сообщение и действие (см. moderate.go).
	p.POST("/moderate", func(c *ocplugin.Ctx) error {
		var req ModerateRequest
		if err := c.Bind(&req); err != nil {
			return c.Error(400, "bad request")
		}
		if err := Moderate(hist, req); err != nil {
			if isRequestError(err) {
				return c.Error(400, err.Error())
			}
			return c.Error(502, err.Error()) // Twitch или хост: «connect it again», «rate limit exceeded», отказ Twitch
		}
		return c.JSON(200, map[string]any{"ok": true})
	})

	// Задержанные AutoMod сообщения: список при открытии виджета и решение стримера (см. automod.go).
	p.GET("/held", func(c *ocplugin.Ctx) error {
		return c.JSON(200, map[string]any{"held": held.List()})
	})
	p.POST("/automod", func(c *ocplugin.Ctx) error {
		var req AutoModRequest
		if err := c.Bind(&req); err != nil {
			return c.Error(400, "bad request")
		}
		ev, err := held.Resolve(req)
		switch {
		case errors.Is(err, errBadAction):
			return c.Error(400, err.Error())
		case errors.Is(err, errNotHeld):
			return c.Error(404, err.Error())
		case err != nil:
			return c.Error(502, err.Error()) // хост: «permission denied», «rate limit exceeded», «connect it again»
		}
		if err := ocplugin.Publish(topicAutoMod, ev); err != nil {
			ocplugin.Warn("не удалось раздать решение AutoMod: " + err.Error())
		}
		return c.JSON(200, map[string]any{"ok": true})
	})

	// Лента событий канала: виджет берёт её при открытии, затем живёт по подписке на topicEvents.
	p.GET("/events", func(c *ocplugin.Ctx) error {
		return c.JSON(200, map[string]any{"events": feed.List()})
	})

	// Сообщение стримера из чата Dashboard (см. send.go).
	p.POST("/send", func(c *ocplugin.Ctx) error {
		var req SendRequest
		if err := c.Bind(&req); err != nil {
			return c.Error(400, "bad request")
		}
		if err := Send(req); err != nil {
			if errors.Is(err, errBadText) {
				return c.Error(400, err.Error())
			}
			return c.Error(502, err.Error()) // хост: «permission denied», «rate limit exceeded», нет аккаунта стримера
		}
		return c.JSON(200, map[string]any{"ok": true})
	})

	// Название и категория стрима из Dashboard (см. stream.go).
	catalog := NewCatalog()
	p.GET("/stream", func(c *ocplugin.Ctx) error {
		ci, err := hostGetChannel()
		if err != nil {
			return c.Error(502, err.Error())
		}
		return c.JSON(200, ci)
	})
	p.POST("/stream", func(c *ocplugin.Ctx) error {
		var req StreamRequest
		if err := c.Bind(&req); err != nil {
			return c.Error(400, "bad request")
		}
		if err := UpdateStream(catalog, req); err != nil {
			if errors.Is(err, errNothing) {
				return c.Error(400, err.Error())
			}
			return c.Error(502, err.Error()) // Twitch или хост: «connect it again», «rate limit exceeded», отказ Twitch
		}
		return c.JSON(200, map[string]any{"ok": true})
	})
	p.GET("/categories", func(c *ocplugin.Ctx) error {
		return c.JSON(200, map[string]any{"categories": catalog.Suggest(c.Query("q"))})
	})

	// История и последнее состояние связи: виджет берёт их при открытии, затем живёт по подписке на topicChat.
	p.GET("/messages", func(c *ocplugin.Ctx) error {
		return c.JSON(200, map[string]any{"messages": hist.Messages(), "status": hist.Status()})
	})
}

func main() {} // обязателен для сборки reactor, остаётся пустым
