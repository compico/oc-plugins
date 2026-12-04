// Лента событий канала для Dashboard (право twitch.events). Новые сверху; события приходят топиком «events», при открытии — GET /events.
(function () {
  var list = document.getElementById("list"), hint = document.getElementById("hint"), seen = {}, MAX = 100;
  if (typeof oc === "undefined" || !oc.hosted) { hint.textContent = "Open this widget in the Overlay Composer Dashboard."; return; }

  var ICONS = { follow: "♥", sub: "★", resub: "★", gift: "🎁", cheer: "💎", raid: "⚑" };
  function plural(n, one, many) { return n + " " + (n === 1 ? one : many); }
  function tier(e) { return e.tier ? " (Tier " + e.tier + ")" : ""; }
  // Текст события: имя отдельно (выделяется), остальное — действие. Ники и сообщения — данные зрителей, только textContent.
  function describe(e) {
    switch (e.kind) {
      case "follow": return " followed";
      case "sub": return " subscribed" + tier(e);
      case "resub": return " resubscribed" + tier(e) + " · " + plural(e.count, "month", "months") + (e.streak > 1 ? ", " + e.streak + " in a row" : "");
      case "gift": return " gifted " + plural(e.count, "sub", "subs") + tier(e);
      case "cheer": return " cheered " + plural(e.count, "bit", "bits");
      case "raid": return " raided with " + plural(e.count, "viewer", "viewers");
    }
    return " " + e.kind;
  }
  function time(at) {
    var d = new Date(at);
    return isNaN(d) ? "" : d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  }
  function build(e) {
    var li = document.createElement("li"); li.className = e.kind;
    var ic = document.createElement("span"); ic.className = "ic"; ic.textContent = ICONS[e.kind] || "•";
    var tx = document.createElement("div"); tx.className = "tx";
    var who = document.createElement("span"); who.className = "who"; who.textContent = e.anonymous ? "Anonymous" : (e.name || e.login || "viewer");
    tx.appendChild(who); tx.appendChild(document.createTextNode(describe(e)));
    if (e.message) { var q = document.createElement("div"); q.className = "q"; q.textContent = e.message; tx.appendChild(q); }
    var tm = document.createElement("span"); tm.className = "tm"; tm.textContent = time(e.at);
    li.appendChild(ic); li.appendChild(tx); li.appendChild(tm);
    return li;
  }
  // Повтор по id (событие пришло и по подписке, и в истории) игнорируется; старое выше лимита убирается.
  function add(e, atEnd) {
    if (!e || !e.id || seen[e.id]) return;
    seen[e.id] = true;
    var li = build(e);
    if (atEnd) list.appendChild(li); else list.insertBefore(li, list.firstChild);
    while (list.children.length > MAX) list.removeChild(list.lastChild);
    hint.hidden = true;
  }

  // Сначала подписка, потом история: событие, пришедшее пока история грузится, не теряется и не дублируется.
  oc.ready.then(function () {
    return oc.plugin.subscribe("events", function (ev) { add(ev, false); });
  }).then(function () {
    return oc.plugin.get("/events");
  }).then(function (r) {
    ((r.body && r.body.events) || []).slice().reverse().forEach(function (e) { add(e, true); });
  }).catch(function () { hint.hidden = false; hint.textContent = "Grant the twitch.events permission to the Twitch tools plugin (Plugins window)."; });
})();
