// App entry: theme (kept in the database) and the hash router.
// #/ = dashboard, #/board/<id> = one board, #/board/<id>/card/<id> = a board with that card open.
(function () {
  function applyTheme(name) {
    document.documentElement.dataset.theme = name;
  }

  // Until the saved choice arrives, follow the system setting.
  applyTheme(window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");

  function toggleTheme() {
    const next = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
    applyTheme(next);
    // The window uses a new port on every start, so localStorage would be lost: save on the server.
    window.api.put("/api/settings", { theme: next }).catch((err) => window.dom.reportError(err));
  }

  // Each navigation gets a token so a slow response from an older page
  // can never overwrite the page the user moved on to.
  let navToken = 0;

  function route() {
    const view = document.getElementById("view");
    // a dialog left open (e.g. browser "back" while a card is open) must not outlive its board
    document.querySelectorAll("dialog[open]").forEach((d) => d.close());
    const token = ++navToken;
    const isCurrent = () => token === navToken;
    const match = location.hash.match(/^#\/board\/(\d+)(?:\/card\/(\d+))?$/);
    if (match) window.showBoard(view, Number(match[1]), isCurrent, match[2] ? Number(match[2]) : null);
    else window.showBoards(view, isCurrent);
  }

  window.reloadView = route; // used to resync the screen after a failed action

  async function start() {
    let settings = {};
    try { settings = await window.api.get("/api/settings"); } catch (_) { /* defaults */ }
    if (settings.theme) applyTheme(settings.theme);

    window.addEventListener("hashchange", route);
    route();
  }

  document.getElementById("theme-toggle").addEventListener("click", toggleTheme);
  start();
})();
