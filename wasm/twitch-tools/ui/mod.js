// Dashboard: читаемый вид (без затухания и тени) и меню модерации у сообщений. Явные настройки (query) не перебиваются.
// Поле ввода: сообщение уходит от имени стримера (право chat.sendAsStreamer). Своё сообщение приходит обратно через чат.
(function () {
  var f = document.getElementById("send"), text = document.getElementById("text"), go = document.getElementById("go"), toastEl = document.getElementById("toast"), tt = 0;
  function note(s, bad) {
    toastEl.textContent = s; toastEl.className = bad ? "bad" : ""; toastEl.hidden = false;
    clearTimeout(tt); tt = setTimeout(function () { toastEl.hidden = true; }, 3500);
  }
  text.addEventListener("input", function () { go.disabled = !text.value.trim(); });
  f.addEventListener("submit", function (e) {
    e.preventDefault();
    var t = text.value.trim();
    if (!t || typeof oc === "undefined" || !oc.hosted) return;
    go.disabled = true; text.readOnly = true;
    oc.plugin.call("POST", "/send", { body: { text: t } }).then(function (r) {
      text.readOnly = false;
      if (r.status >= 400) { go.disabled = false; note((r.body && r.body.error) || "Failed (" + r.status + ")", true); return; }
      text.value = ""; text.focus();
    }, function (err) { text.readOnly = false; go.disabled = false; note("Plugin error: " + (err && err.message ? err.message : err), true); });
  });
})();

OCChat.start({
  moderation: true,
  defaults: { maxMessages: 200, fadeSeconds: 0, msgSize: 16, nickSize: 16, padding: 4, gap: 4, msgColor: "#e8e8ec", shadow: false }
});
