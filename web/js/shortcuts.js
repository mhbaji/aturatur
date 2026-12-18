// Global keyboard shortcuts and the help dialog.
//   /  focus the board search     N  add a card to the first list     ?  show this help
(function () {
  const { t } = window.i18n;
  const { h } = window.dom;

  function showHelp() {
    if (document.querySelector("dialog.help-dialog")) return;
    const rows = [
      ["/", "help.search"],
      ["N", "help.new_card"],
      ["Esc", "help.cancel"],
      ["?", "help.help"],
    ];
    const dialog = h("dialog", { class: "dialog help-dialog" },
      h("form", { method: "dialog" },
        h("h2", { class: "help-title", text: t("help.title") }),
        h("table", { class: "help-table" },
          rows.map(([key, text]) => h("tr", {}, h("td", {}, h("kbd", { text: key })), h("td", { text: t(text) })))),
        h("div", { class: "row end" }, h("button", { class: "btn", text: t("help.close") }))));
    dialog.addEventListener("close", () => dialog.remove());
    document.body.append(dialog);
    dialog.showModal();
  }

  function isTyping(el) {
    const tag = el && el.tagName;
    return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || (el && el.isContentEditable);
  }

  document.addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (isTyping(e.target) || document.querySelector("dialog[open], .popup-menu")) return;

    if (e.key === "/") {
      const search = document.getElementById("board-search");
      if (search) { e.preventDefault(); search.focus(); }
    } else if (e.key === "n" || e.key === "N") {
      const add = document.querySelector(".list > .add-form > .add-trigger:not([hidden])");
      if (add) { e.preventDefault(); add.click(); }
    } else if (e.key === "?") {
      e.preventDefault();
      showHelp();
    }
  });

  document.getElementById("help-btn").addEventListener("click", showHelp);
})();
