// Dashboard: читаемый вид (без затухания и тени) и меню модерации у сообщений. Явные настройки (query) не перебиваются.
// Поле ввода: сообщение уходит от имени стримера (право chat.sendAsStreamer). Своё сообщение приходит обратно через чат.
var toastEl = document.getElementById("toast"), tt = 0;
function note(s, bad) {
  toastEl.textContent = s; toastEl.className = bad ? "bad" : ""; toastEl.hidden = false;
  clearTimeout(tt); tt = setTimeout(function () { toastEl.hidden = true; }, 3500);
}

(function () {
  var f = document.getElementById("send"), text = document.getElementById("text"), go = document.getElementById("go");
  text.addEventListener("input", function () { go.disabled = !text.value.trim(); });
  // Страница плагина открыта под CSP «sandbox allow-scripts» без allow-forms: браузер не вызывает submit у формы, поэтому
  // отправку ловим сами — по клику на кнопку и по Enter (не во время набора через IME и не с Shift).
  function send() {
    var t = text.value.trim();
    if (!t || text.readOnly || typeof oc === "undefined" || !oc.hosted) return;
    go.disabled = true; text.readOnly = true;
    oc.plugin.call("POST", "/send", { body: { text: t } }).then(function (r) {
      text.readOnly = false;
      if (r.status >= 400) { go.disabled = false; note((r.body && r.body.error) || "Failed (" + r.status + ")", true); return; }
      text.value = ""; text.focus();
    }, function (err) { text.readOnly = false; go.disabled = false; note("Plugin error: " + (err && err.message ? err.message : err), true); });
  }
  go.addEventListener("click", send);
  text.addEventListener("keydown", function (e) {
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); send(); }
  });
  f.addEventListener("submit", function (e) { e.preventDefault(); });
})();

// Сообщения, которые AutoMod задержал до решения стримера (право chat.automod). Они приходят отдельным топиком «automod», а не в чат:
// в виджет для OBS (main.js) их нет. Панель над чатом; пока ничего не ждёт решения, её не видно.
(function () {
  var box = document.getElementById("held"), chat = document.getElementById("chat"), items = {};
  if (typeof oc === "undefined" || !oc.hosted) return;

  function layout() { chat.style.top = box.hidden ? "0" : box.offsetHeight + "px"; }
  function why(e) {
    if (e.reason === "blocked_term") return "blocked term";
    return (e.category || "AutoMod") + (e.level ? " · level " + e.level : "");
  }
  // Текст со словами, которые поймал AutoMod: позиции — в символах (code points), собираем узлами, без innerHTML.
  function fill(el, text, spans) {
    var chars = Array.from(text || ""), hit = new Array(chars.length), i, k;
    (spans || []).forEach(function (s) { for (k = Math.max(0, s.start | 0); k < Math.min(chars.length, s.end | 0); k++) hit[k] = true; });
    i = 0;
    while (i < chars.length) {
      var on = !!hit[i], j = i;
      while (j < chars.length && !!hit[j] === on) j++;
      var node = on ? document.createElement("mark") : document.createElement("span");
      node.textContent = chars.slice(i, j).join("");
      el.appendChild(node);
      i = j;
    }
  }
  function build(e) {
    var row = document.createElement("div"); row.className = "h";
    var head = document.createElement("div"); head.className = "hh";
    var who = document.createElement("b"); who.textContent = e.name || e.login || "viewer";
    var tag = document.createElement("span"); tag.className = "why"; tag.textContent = why(e);
    head.appendChild(who); head.appendChild(tag);
    var body = document.createElement("div"); body.className = "ht"; fill(body, e.text, e.boundaries);
    var btns = document.createElement("div"); btns.className = "hb";
    var ok = document.createElement("button"); ok.type = "button"; ok.className = "ok"; ok.textContent = "Allow";
    var no = document.createElement("button"); no.type = "button"; no.className = "no"; no.textContent = "Deny";
    ok.addEventListener("click", function () { resolve(e.messageId, "allow", [ok, no]); });
    no.addEventListener("click", function () { resolve(e.messageId, "deny", [ok, no]); });
    btns.appendChild(ok); btns.appendChild(no);
    row.appendChild(head); row.appendChild(body); row.appendChild(btns);
    return row;
  }
  function recount() {
    var n = box.querySelectorAll(".h").length;
    box.hidden = n === 0;
    var t = box.querySelector(".title"); if (t) t.textContent = "Held by AutoMod (" + n + ")";
    layout();
  }
  function add(e) {
    if (!e || !e.messageId) return;
    if (!box.querySelector(".title")) { var t = document.createElement("div"); t.className = "title"; box.appendChild(t); }
    if (items[e.messageId]) items[e.messageId].remove();
    items[e.messageId] = build(e);
    box.appendChild(items[e.messageId]);
    recount();
  }
  function drop(id) {
    if (items[id]) { items[id].remove(); delete items[id]; recount(); }
  }
  function resolve(id, action, btns) {
    btns.forEach(function (b) { b.disabled = true; });
    oc.plugin.call("POST", "/automod", { body: { messageId: id, action: action } }).then(function (r) {
      if (r.status >= 400) {
        btns.forEach(function (b) { b.disabled = false; });
        // 404: решение уже принято в другом месте — событие update уберёт строку само, но на всякий случай убираем сразу
        if (r.status === 404) { drop(id); return; }
        note((r.body && r.body.error) || "Failed (" + r.status + ")", true);
        return;
      }
      drop(id);
    }, function (err) {
      btns.forEach(function (b) { b.disabled = false; });
      note("Plugin error: " + (err && err.message ? err.message : err), true);
    });
  }

  // Сначала подписка, потом список: событие, пришедшее пока список грузится, не теряется (add заменяет повтор, update убирает).
  oc.ready.then(function () {
    return oc.plugin.subscribe("automod", function (ev) {
      if (ev.event === "hold") add(ev); else if (ev.event === "update") drop(ev.messageId);
    });
  }).then(function () {
    return oc.plugin.get("/held");
  }).then(function (r) {
    ((r.body && r.body.held) || []).forEach(add);
  }).catch(function () { /* без права chat.automod панели просто нет; чат работает как обычно */ });
  window.addEventListener("resize", layout);
})();

OCChat.start({
  moderation: true,
  defaults: { maxMessages: 200, fadeSeconds: 0, msgSize: 16, nickSize: 16, padding: 4, gap: 4, msgColor: "#e8e8ec", shadow: false }
});
