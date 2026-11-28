// Dashboard: читаемый вид (без затухания и тени) и меню модерации у сообщений. Явные настройки (query) не перебиваются.
OCChat.start({
  moderation: true,
  defaults: { maxMessages: 200, fadeSeconds: 0, msgSize: 16, nickSize: 16, padding: 4, gap: 4, msgColor: "#e8e8ec", shadow: false }
});
