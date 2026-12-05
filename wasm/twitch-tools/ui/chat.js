(function () {
  "use strict";
  // Общий код виджетов чата: OBS-виджет (main.js) и Dashboard с модерацией (mod.js). opts: {defaults, moderation}.
  window.OCChat = { start: function (opts) {
    opts = opts || {};
  // Значения по умолчанию совпадают с settings.go (это проверяет тест); редактор передаёт только изменённые настройки в query.
  var Q = new URLSearchParams(location.search);
  function str(k, d) { return Q.has(k) ? Q.get(k) : d; }
  function num(k, d) { var v = parseFloat(Q.get(k)); return isFinite(v) ? v : d; }
  function bool(k, d) { return Q.has(k) ? Q.get(k) === "true" : d; }

  var S = {
    maxMessages: Math.max(1, num("maxMessages", 20)), fadeSeconds: Math.max(0, num("fadeSeconds", 0)),
    direction: str("direction", "bottom"), gap: num("gap", 6),
    hideCommands: bool("hideCommands", true), showEmotes: bool("showEmotes", true),
    showBadges: bool("showBadges", true), showSubs: bool("showSubs", true), showRaids: bool("showRaids", true), showStreaks: bool("showStreaks", true),
    show7tv: bool("show7tv", true), showBttv: bool("showBttv", true), showFfz: bool("showFfz", true),
    ignore: str("ignoreUsers", "nightbot,streamelements,moobot").toLowerCase().split(",").map(function (s) { return s.trim(); }).filter(Boolean),
    msgFont: str("msgFont", "Segoe UI"), msgSize: num("msgSize", 28), msgColor: str("msgColor", "#ffffff"), msgBold: bool("msgBold", false), shadow: bool("shadow", true),
    nickFont: str("nickFont", "Segoe UI"), nickSize: num("nickSize", 28), nickBold: bool("nickBold", true),
    useTwitchColor: bool("useTwitchColor", true), nickColor: str("nickColor", "#9146ff"), separator: str("separator", ": "),
    bgColor: str("bgColor", "#000000"), bgOpacity: num("bgOpacity", 0), padding: num("padding", 6), radius: num("radius", 8),
    googleFonts: bool("googleFonts", false)
  };

  // Оболочка (Dashboard) задаёт свои умолчания; явно заданные в query настройки не перебиваются.
  Object.keys(opts.defaults || {}).forEach(function (k) { if (!Q.has(k)) S[k] = opts.defaults[k]; });
  var moderation = !!opts.moderation;

  var chat = document.getElementById("chat"), hint = document.getElementById("hint");
  chat.style.justifyContent = S.direction === "top" ? "flex-start" : "flex-end";

  function showHint(t) { if (t) { hint.textContent = t; hint.hidden = false; } else hint.hidden = true; }

  function rgba(hex, a) {
    var h = hex.replace("#", "");
    if (h.length === 3) h = h.split("").map(function (c) { return c + c; }).join("");
    var n = parseInt(h.slice(0, 6), 16);
    return "rgba(" + (n >> 16 & 255) + "," + (n >> 8 & 255) + "," + (n & 255) + "," + a + ")";
  }
  function fontStack(name) { return '"' + name.replace(/["\\]/g, "") + '", system-ui, sans-serif'; }

  if (S.googleFonts) {
    [S.msgFont, S.nickFont].forEach(function (f) {
      var l = document.createElement("link");
      l.rel = "stylesheet";
      l.href = "https://fonts.googleapis.com/css2?family=" + encodeURIComponent(f).replace(/%20/g, "+") + ":wght@400;700&display=swap";
      document.head.appendChild(l);
    });
  }

  var PALETTE = ["#ff4a4a", "#ff8a1f", "#e6c200", "#3ecf5b", "#1fc7c7", "#4aa3ff", "#a56bff", "#ff5fb0"];
  function fallbackColor(name) {
    var h = 0;
    for (var i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) >>> 0;
    return PALETTE[h % PALETTE.length];
  }

  function hasMessage(id) {
    return !!id && !!chat.querySelector('[data-id="' + String(id).replace(/["\\]/g, "") + '"]');
  }

  // Сообщение приходит из плагина уже нарезанным: parts — текст или смайл со ссылкой на картинку. Позиции считать не нужно.
  // Смайлы выводятся только картинками по ссылке из parts; всё остальное — текстом (textContent), HTML из сообщений не строится.
  function accept(m, replay) {
    var login = String(m.login || "").toLowerCase();
    if (m.notice) {
      if (!noticeOn(m.notice) || hasMessage(m.id)) return;
      if (replay && S.fadeSeconds > 0 && m.timestamp && Date.now() - m.timestamp > S.fadeSeconds * 1000) return;
      addNotice(m, login);
      return;
    }
    if (S.ignore.indexOf(login) >= 0) return;
    if (S.hideCommands && String(m.text || "")[0] === "!") return;
    if (hasMessage(m.id)) return;
    // История открывается задним числом: сообщения старше времени жизни показывать уже не нужно.
    if (replay && S.fadeSeconds > 0 && m.timestamp && Date.now() - m.timestamp > S.fadeSeconds * 1000) return;
    addMessage(m, login);
  }
  function removeById(id) {
    var m = chat.querySelector('[data-id="' + String(id || "").replace(/["\\]/g, "") + '"]'); if (m) m.remove();
  }
  function clearChat(login) {
    if (!login) chat.replaceChildren();
    else chat.querySelectorAll(".msg").forEach(function (e) { if (e.dataset.login === login.toLowerCase()) e.remove(); });
  }

  // Картинки смайлов принимаются только с адресов, которые строит хост: Twitch, 7TV, BTTV, FFZ.
  var SAFE = [
    /^https:\/\/static-cdn\.jtvnw\.net\/emoticons\/v2\/[A-Za-z0-9_]+\/[a-z]+\/[a-z]+\/[0-9.]+$/,
    /^https:\/\/cdn\.7tv\.app\/emote\/[A-Za-z0-9]+\/[0-9]x\.(webp|avif|png|gif)$/,
    /^https:\/\/cdn\.betterttv\.net\/emote\/[A-Za-z0-9]+\/[0-9]x(\.(webp|png|gif))?$/,
    /^https:\/\/cdn\.frankerfacez\.com\/emote\/[0-9]+\/[0-9]+(\.(webp|png))?$/
  ];
  function safeURL(u) { u = String(u || ""); return SAFE.some(function (re) { return re.test(u); }); }
  // Показан ли смайл этого сервиса (provider пуст у смайлов Twitch).
  function providerOn(p) {
    switch (p.provider) {
      case "": case undefined: return S.showEmotes;
      case "7tv": return S.show7tv;
      case "bttv": return S.showBttv;
      case "ffz": return S.showFfz;
    }
    return false;
  }

  // Общая заготовка строки чата: оформление из настроек.
  function newEl(m, login, cls) {
    var el = document.createElement("div");
    el.className = cls;
    if (m.id) el.dataset.id = m.id;
    el.dataset.login = login;
    el.style.marginTop = S.direction === "bottom" ? S.gap + "px" : "0";
    el.style.marginBottom = S.direction === "top" ? S.gap + "px" : "0";
    el.style.padding = S.padding + "px";
    el.style.borderRadius = S.radius + "px";
    el.style.background = S.bgOpacity > 0 ? rgba(S.bgColor, S.bgOpacity / 100) : "transparent";
    el.style.fontFamily = fontStack(S.msgFont);
    el.style.fontSize = S.msgSize + "px";
    el.style.color = S.msgColor;
    el.style.fontWeight = S.msgBold ? "700" : "400";
    if (S.shadow) el.style.textShadow = "0 1px 3px rgba(0,0,0,.85), 0 0 2px rgba(0,0,0,.8)";
    return el;
  }

  // Строка попадает в чат; лишнее старое убирается, у исчезающих сообщений ставится таймер.
  function place(el) {
    if (S.direction === "top") chat.insertBefore(el, chat.firstChild); else chat.appendChild(el);
    trim();
    if (S.fadeSeconds > 0) {
      setTimeout(function () { el.classList.add("fade"); setTimeout(function () { el.remove(); }, 700); }, S.fadeSeconds * 1000);
    }
  }

  // Значки перед ником: картинки только с адресов Twitch, подпись — всплывающая подсказка.
  var SAFE_BADGE = /^https:\/\/static-cdn\.jtvnw\.net\/badges\/v1\/[A-Za-z0-9-]+\/[1-4]$/;
  function badgesEl(m) {
    var list = (m.badgeImages || []).filter(function (b) { return b && SAFE_BADGE.test(String(b.url || "")); });
    if (!S.showBadges || !list.length) return null;
    var box = document.createElement("span");
    box.className = "badges";
    list.forEach(function (b) {
      var img = document.createElement("img");
      img.className = "badge"; img.src = b.url; img.alt = b.title || b.set || ""; img.title = b.title || b.set || "";
      box.appendChild(img);
    });
    return box;
  }

  // Куски текста: смайлы картинками, остальное текстом. Смайл «нулевой ширины» ложится поверх предыдущего смайла
  // (между ними только пробелы); без него рисуется обычным.
  function fillParts(t, m) {
    var parts = m.parts && m.parts.length ? m.parts : [{ text: m.text || "" }];
    var prev = null;
    parts.forEach(function (p) {
      if (p.emote) {
        if (S.showEmotes && providerOn(p) && safeURL(p.url)) {
          var img = document.createElement("img");
          img.className = "emote"; img.alt = p.name || ""; img.title = p.name || "";
          img.src = p.url;
          if (p.zeroWidth && prev) {
            img.className = "emote over";
            prev.appendChild(img);
          } else {
            var box = document.createElement("span");
            box.className = "estack";
            box.appendChild(img);
            t.appendChild(box);
            prev = box;
          }
        } else {
          t.appendChild(document.createTextNode(p.name || ""));
          prev = null;
        }
      } else {
        var s = p.text || "";
        t.appendChild(document.createTextNode(s));
        if (/\S/.test(s)) prev = null;
      }
    });
  }

  // Служебное сообщение Twitch (подписка, рейд, серия просмотров): плашка с готовым текстом Twitch и, если зритель что-то
  // приложил, его сообщением ниже. Текст — только textContent.
  var NOTICE_ICON = { sub: "\u2605", resub: "\u2605", subgift: "\uD83C\uDF81", submysterygift: "\uD83C\uDF81", raid: "\u2691", watchstreak: "\uD83D\uDD25" };
  function noticeOn(n) {
    switch (n.kind) {
      case "sub": case "resub": case "subgift": case "submysterygift": return S.showSubs;
      case "raid": return S.showRaids;
      case "watchstreak": return S.showStreaks;
    }
    return false;
  }
  function addNotice(m, login) {
    var n = m.notice;
    var el = newEl(m, login, "msg notice " + String(n.kind).replace(/[^a-z]/g, ""));
    var head = document.createElement("div");
    head.className = "nhead";
    var ic = document.createElement("span");
    ic.className = "nicon"; ic.textContent = NOTICE_ICON[n.kind] || "\u2022";
    var tx = document.createElement("span");
    tx.className = "ntext"; tx.textContent = n.text || "";
    head.append(ic, tx);
    el.appendChild(head);
    if (m.text) {
      var t = document.createElement("div");
      t.className = "text nmsg";
      fillParts(t, m);
      el.appendChild(t);
    }
    place(el);
  }

  function addMessage(m, login) {
    var el = newEl(m, login, "msg" + (m.action ? " action" : ""));

    var n = document.createElement("span");
    n.className = "nick";
    n.textContent = (m.displayName || login) + S.separator;
    n.style.fontFamily = fontStack(S.nickFont);
    n.style.fontSize = S.nickSize + "px";
    n.style.fontWeight = S.nickBold ? "700" : "400";
    n.style.color = S.useTwitchColor ? (/^#[0-9a-f]{6}$/i.test(m.color || "") ? m.color : fallbackColor(login)) : S.nickColor;

    var t = document.createElement("span");
    t.className = "text";
    fillParts(t, m);
    if (m.action) t.style.color = n.style.color;

    var bd = badgesEl(m);
    if (bd) el.appendChild(bd);
    el.append(n, t);
    if (moderation && canModerate(m)) {
      el.style.paddingRight = (S.padding + 30) + "px";
      el.style.position = "relative";
      var b = document.createElement("button");
      b.className = "more"; b.type = "button"; b.textContent = "\u22EF"; b.title = "Moderation";
      b.onclick = function (e) { e.stopPropagation(); openMenu(b, m); };
      el.appendChild(b);
    }
    place(el);
  }

  // Убираем самые старые сообщения: по количеству и пока всё не помещается по высоте.
  function trim() {
    var old = function () { return S.direction === "top" ? chat.lastElementChild : chat.firstElementChild; };
    while (chat.children.length > S.maxMessages) old().remove();
    while (chat.scrollHeight > chat.clientHeight + 1 && chat.children.length > 1) old().remove();
  }


  // ---------- модерация (Dashboard) ----------
  // Стримера и модераторов Twitch не даёт наказать: им предлагаем только то, что разрешено (модератору — удалить сообщение).
  function canModerate(m) { return !!m.id && !m.isBroadcaster; }
  function canPunish(m) { return !!m.userId && !m.isBroadcaster && !m.isMod && !m.fromBot; }

  var pop = null, popAnchor = null, hover = false, pending = [], banArmed = false;
  var pendingEl = document.getElementById("pending"), toastEl = document.getElementById("toast"), toastTimer = 0;

  function paused() { return moderation && (hover || !!pop); }
  function showPending() {
    if (!pendingEl) return;
    pendingEl.textContent = pending.length ? pending.length + " new \u2014 move the mouse away" : "";
    pendingEl.hidden = !pending.length;
  }
  function flushPending() {
    if (paused()) return;
    var list = pending; pending = [];
    list.forEach(function (m) { accept(m, false); });
    showPending();
  }
  function toast(text, bad) {
    if (!toastEl) return;
    toastEl.textContent = text; toastEl.className = bad ? "bad" : ""; toastEl.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { toastEl.hidden = true; }, 3500);
  }

  function closeMenu() {
    if (pop) { pop.remove(); pop = null; popAnchor = null; banArmed = false; flushPending(); }
  }

  function run(action, m, seconds, done) {
    closeMenu();
    oc.plugin.call("POST", "/moderate", { body: { action: action, messageId: m.id, seconds: seconds || 0 } }).then(function (r) {
      if (r.status >= 400) toast((r.body && r.body.error) || "Failed (" + r.status + ")", true);
      else toast(done);
    }, function (e) { toast("Plugin error: " + (e && e.message ? e.message : e), true); });
  }

  function item(label, cls, on) {
    var b = document.createElement("button");
    b.type = "button"; b.className = "it" + (cls ? " " + cls : ""); b.textContent = label; b.onclick = on;
    return b;
  }

  function openMenu(anchor, m) {
    if (pop && popAnchor === anchor) { closeMenu(); return; }
    closeMenu();
    pop = document.createElement("div");
    pop.id = "pop"; popAnchor = anchor;
    var head = document.createElement("div");
    head.className = "ph"; head.textContent = m.displayName || m.login || "";
    pop.appendChild(head);
    pop.appendChild(item("Delete message", "", function () { run("delete", m, 0, "Message deleted"); }));
    if (canPunish(m)) {
      var row = document.createElement("div");
      row.className = "row";
      var lab = document.createElement("span");
      lab.textContent = "Timeout"; row.appendChild(lab);
      [["1m", 60], ["5m", 300], ["10m", 600], ["30m", 1800]].forEach(function (t) {
        row.appendChild(item(t[0], "t", function () { run("timeout", m, t[1], "Timed out for " + t[0]); }));
      });
      pop.appendChild(row);
      var ban = item("Ban", "danger", function () {
        if (!banArmed) { banArmed = true; ban.textContent = "Click again to ban"; return; }
        run("ban", m, 0, "Banned");
      });
      pop.appendChild(ban);
    }
    document.body.appendChild(pop);
    var r = anchor.getBoundingClientRect(), w = pop.offsetWidth, h = pop.offsetHeight;
    var left = Math.max(4, Math.min(r.right - w, window.innerWidth - w - 4));
    var top = r.bottom + 2;
    if (top + h > window.innerHeight - 4) top = Math.max(4, r.top - h - 2);
    pop.style.left = left + "px"; pop.style.top = top + "px";
  }

  if (moderation) {
    document.addEventListener("pointerdown", function (e) { if (pop && !pop.contains(e.target) && e.target !== popAnchor) closeMenu(); }, true);
    document.addEventListener("keydown", function (e) { if (e.key === "Escape") closeMenu(); });
    window.addEventListener("blur", closeMenu);
    document.addEventListener("mousemove", function () { hover = true; });
    document.documentElement.addEventListener("mouseleave", function () { hover = false; flushPending(); });
  }

  function status(s) {
    if (s && s.connected === false) showHint("Chat is not connected" + (s.error ? ": " + s.error : ". Connect the Streamer account in Overlay Composer"));
    else showHint("");
  }

  // События плагина: {event: message|notice|delete|clear|status, ...} — тот же формат, что присылает OC.
  function apply(ev, replay) {
    if (!ev) return;
    if (pop && popAnchor && !popAnchor.isConnected) closeMenu();
    if ((ev.event === "message" || ev.event === "notice") && ev.message) { if (!replay && paused()) { pending.push(ev.message); showPending(); } else accept(ev.message, replay); }
    else if (ev.event === "delete") { if (ev.targetId) pending = pending.filter(function (m) { return m.id !== ev.targetId; }); if (ev.targetId) removeById(ev.targetId); else if (ev.login) clearChat(ev.login); }
    else if (ev.event === "clear") clearChat(ev.login);
    else if (ev.event === "status") status(ev);
  }

  if (typeof oc === "undefined" || !oc.hosted) { showHint("Open this widget through Overlay Composer"); return; }

  // Сначала подписка, потом история: события, пришедшие пока история загружается, ждут в очереди и не теряются; повторы отсекает hasMessage.
  var ready = false, queue = [];
  oc.ready.then(function () {
    return oc.plugin.subscribe("chat", function (ev) { if (ready) apply(ev, false); else queue.push(ev); });
  }).then(function () {
    return oc.plugin.get("/messages");
  }).then(function (r) {
    var body = r.body || {};
    (body.messages || []).forEach(function (m) { accept(m, true); });
    status(body.status);
    ready = true;
    queue.forEach(function (ev) { apply(ev, false); });
    queue = [];
  }).catch(function (e) {
    showHint("Chat plugin error: " + (e && e.message ? e.message : e));
  });
  } };
})();
