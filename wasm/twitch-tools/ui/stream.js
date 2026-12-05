(function () {
  "use strict";
  // Dashboard: название и категория стрима. Поиск категорий — debounce, ответы на устаревшие запросы отбрасываются; список подбирает
  // плагин (аббревиатуры, недавние, популярные). Отправляется только то, что изменено.
  var DEBOUNCE_MS = 400, TITLE_MAX = 140;
  var $ = function (id) { return document.getElementById(id); };
  var title = $("title"), cat = $("cat"), list = $("list"), save = $("save"), msg = $("msg"), count = $("count"), art = $("art");
  var current = { title: "", gameId: "", gameName: "", boxArt: "" }; // что сейчас на Twitch
  var picked = null;     // выбранная в списке категория {id, name}; null — не меняли
  var items = [], active = -1, seq = 0, timer = 0, loaded = false;

  function say(text, cls) { msg.textContent = text || ""; msg.className = cls || ""; }
  function esc(s) { return s.replace(/[&<>"']/g, function (c) { return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]; }); }

  // Картинка категории: только с CDN Twitch (хост отдаёт такие же адреса, это вторая проверка).
  var ART_HOST = "https://static-cdn.jtvnw.net/";
  function safeArt(u) { return typeof u === "string" && u.indexOf(ART_HOST) === 0 ? u : ""; }
  function setArt(u) { u = safeArt(u); art.hidden = !u; if (u) art.src = u; else art.removeAttribute("src"); }

  function dirty() {
    var titleChanged = loaded && title.value.trim() !== current.title && title.value.trim() !== "";
    var catChanged = !!picked && picked.id !== current.gameId;
    return { title: titleChanged, cat: catChanged, any: titleChanged || catChanged };
  }
  function refresh() {
    count.textContent = title.value.length + "/" + TITLE_MAX;
    save.disabled = !dirty().any;
  }

  // ---- список категорий ----
  function show(open) {
    list.hidden = !open;
    cat.setAttribute("aria-expanded", open ? "true" : "false");
  }
  function highlight(name, q) {
    var i = q ? name.toLowerCase().indexOf(q.toLowerCase()) : -1;
    if (i < 0) return esc(name);
    return esc(name.slice(0, i)) + "<mark>" + esc(name.slice(i, i + q.length)) + "</mark>" + esc(name.slice(i + q.length));
  }
  function render(q) {
    list.innerHTML = "";
    if (!items.length) {
      var none = document.createElement("li");
      none.className = "none"; none.textContent = q ? "Nothing found" : "No suggestions"; list.appendChild(none);
      active = -1; return;
    }
    items.forEach(function (c, i) {
      var li = document.createElement("li");
      li.setAttribute("role", "option"); li.id = "opt" + i;
      li.setAttribute("aria-selected", i === active ? "true" : "false");
      var a = safeArt(c.boxArt);
      li.innerHTML = (a ? '<img class="th" alt="" src="' + esc(a) + '">' : '<span class="th"></span>') + "<span>" + highlight(c.name, q) + "</span>";
      li.onmousedown = function (e) { e.preventDefault(); choose(c); }; // раньше blur поля
      list.appendChild(li);
    });
  }
  function move(d) {
    if (!items.length) return;
    active = (active + d + items.length) % items.length;
    render(cat.value.trim());
    cat.setAttribute("aria-activedescendant", "opt" + active);
    var el = $("opt" + active); if (el && el.scrollIntoView) el.scrollIntoView({ block: "nearest" });
  }
  function choose(c) {
    picked = c; cat.value = c.name; setArt(c.boxArt); show(false); say(""); refresh();
  }

  function search() {
    var q = cat.value.trim(), my = ++seq;
    oc.plugin.call("GET", "/categories", { query: { q: q } }).then(function (r) {
      if (my !== seq) return; // пока ждали, текст изменился
      items = (r.status < 400 && r.body && r.body.categories) || [];
      active = items.length && q ? 0 : -1;
      render(q); show(document.activeElement === cat);
    }, function () { if (my === seq) { items = []; render(q); } });
  }
  function schedule() {
    clearTimeout(timer);
    timer = setTimeout(search, DEBOUNCE_MS);
  }

  cat.addEventListener("input", function () {
    picked = null; // текст правят — прежний выбор недействителен
    refresh(); say("");
    schedule();
  });
  cat.addEventListener("focus", function () { if (!items.length) search(); else show(true); });
  cat.addEventListener("blur", function () { show(false); if (!picked && cat.value.trim() === "") cat.value = ""; });
  cat.addEventListener("keydown", function (e) {
    if (e.key === "ArrowDown") { e.preventDefault(); if (list.hidden) { show(true); } else move(1); }
    else if (e.key === "ArrowUp") { e.preventDefault(); move(-1); }
    else if (e.key === "Enter" && !list.hidden && active >= 0 && items[active]) { e.preventDefault(); choose(items[active]); }
    else if (e.key === "Enter" && !e.isComposing) { e.preventDefault(); submit(); }
    else if (e.key === "Escape" && !list.hidden) { e.preventDefault(); show(false); }
  });
  title.addEventListener("input", function () { refresh(); say(""); });

  // ---- загрузка и сохранение ----
  function applyCurrent(ci) {
    current = { title: ci.title || "", gameId: ci.gameId || "", gameName: ci.gameName || "", boxArt: ci.boxArt || "" };
    loaded = true;
    if (document.activeElement !== title) title.value = current.title;
    if (document.activeElement !== cat) { cat.value = current.gameName; picked = null; setArt(current.boxArt); }
    cat.placeholder = current.gameName || "Search a category (for example: ds, minecraft)";
    refresh();
  }
  function load() {
    oc.plugin.call("GET", "/stream").then(function (r) {
      if (r.status >= 400) { say((r.body && r.body.error) || "Could not read the channel", "bad"); return; }
      applyCurrent(r.body || {});
    }, function (e) { say("Plugin error: " + (e && e.message ? e.message : e), "bad"); });
  }

  // Страница плагина открыта под CSP «sandbox allow-scripts» без allow-forms: браузер не вызывает submit у формы, поэтому
  // сохранение ловим сами — по клику на кнопку и по Enter в полях (в списке категорий Enter выбирает пункт).
  function submit() {
    var d = dirty();
    if (!d.any || save.disabled) return;
    var body = {};
    if (d.title) body.title = title.value.trim();
    if (d.cat) { body.gameId = picked.id; body.gameName = picked.name; }
    else if (cat.value.trim() !== "" && cat.value.trim() !== current.gameName) { say("Choose a category from the list", "bad"); return; }
    save.disabled = true; say("Saving…");
    oc.plugin.call("POST", "/stream", { body: body }).then(function (r) {
      if (r.status >= 400) { say((r.body && r.body.error) || "Failed (" + r.status + ")", "bad"); refresh(); return; }
      say("Saved", "ok");
      if (body.title !== undefined) current.title = body.title;
      if (body.gameId !== undefined) { current.gameId = body.gameId; current.gameName = body.gameName; current.boxArt = safeArt(picked && picked.boxArt); }
      picked = null; items = [];
      refresh(); load();
      setTimeout(function () { if (msg.className === "ok") say(""); }, 3000);
    }, function (e2) { say("Plugin error: " + (e2 && e2.message ? e2.message : e2), "bad"); refresh(); });
  }
  save.addEventListener("click", submit);
  title.addEventListener("keydown", function (e) {
    if (e.key === "Enter" && !e.isComposing) { e.preventDefault(); submit(); }
  });
  $("f").addEventListener("submit", function (e) { e.preventDefault(); });

  oc.ready.then(function () { refresh(); load(); });
  window.addEventListener("focus", function () { if (!dirty().any) load(); });
})();
