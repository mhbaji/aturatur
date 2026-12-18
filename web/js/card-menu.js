// Popup menu used by the "⋯" buttons (card: Edit, Move, Delete; checklist item: Duplicate, …).
// One menu at a time, closes on outside click, Escape or choosing an item; arrow keys move between items.
(function () {
  const { t } = window.i18n;
  const { h } = window.dom;

  let current = null; // { menu, anchor, cleanup }

  function closeMenu(restoreFocus) {
    if (!current) return;
    const { menu, anchor, cleanup } = current;
    current = null;
    cleanup();
    menu.remove();
    if (restoreFocus) anchor.focus(); // before aria-expanded flips, while the button is still visible
    anchor.setAttribute("aria-expanded", "false");
  }

  // items: [{ label, onSelect, danger }]
  function openMenu(anchor, items, label) {
    if (current && current.anchor === anchor) { closeMenu(true); return; }
    closeMenu(false);

    const buttons = items.map((item) => h("button", {
      class: "menu-item" + (item.danger ? " is-danger" : ""), type: "button", role: "menuitem", text: item.label,
      onClick: () => { closeMenu(false); item.onSelect(); },
    }));
    const menu = h("div", { class: "popup-menu", role: "menu", "aria-label": label || t("menu.card") }, buttons);
    // A modal <dialog> sits in the browser's top layer, above anything added to <body>,
    // so a menu opened from inside one must live inside it to receive clicks.
    (anchor.closest("dialog") || document.body).append(menu);

    // fixed position under the button, flipped/shifted to stay inside the window
    const r = anchor.getBoundingClientRect();
    const m = menu.getBoundingClientRect();
    const left = Math.max(8, Math.min(r.right - m.width, window.innerWidth - m.width - 8));
    const top = r.bottom + 4 + m.height > window.innerHeight ? Math.max(8, r.top - m.height - 4) : r.bottom + 4;
    menu.style.left = left + "px";
    menu.style.top = top + "px";
    anchor.setAttribute("aria-expanded", "true");

    const onDown = (e) => { if (!menu.contains(e.target) && e.target !== anchor) closeMenu(false); };
    const onKey = (e) => {
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); closeMenu(true); return; }
      const i = buttons.indexOf(document.activeElement);
      if (e.key === "ArrowDown") { e.preventDefault(); buttons[(i + 1) % buttons.length].focus(); }
      else if (e.key === "ArrowUp") { e.preventDefault(); buttons[(i - 1 + buttons.length) % buttons.length].focus(); }
      else if (e.key === "Tab") closeMenu(false);
    };
    const onScroll = () => closeMenu(false);
    document.addEventListener("mousedown", onDown, true);
    document.addEventListener("keydown", onKey, true);
    window.addEventListener("resize", onScroll);
    document.addEventListener("scroll", onScroll, true);
    current = {
      menu, anchor,
      cleanup() {
        document.removeEventListener("mousedown", onDown, true);
        document.removeEventListener("keydown", onKey, true);
        window.removeEventListener("resize", onScroll);
        document.removeEventListener("scroll", onScroll, true);
      },
    };
    buttons[0].focus();
  }

  // The button itself, ready to put into a card.
  function createCardMenuButton({ onEdit, onMove, onDelete }) {
    const btn = h("button", {
      class: "icon-btn card-menu-btn", type: "button", text: "⋯",
      title: t("menu.card"), "aria-label": t("menu.card"), "aria-haspopup": "menu", "aria-expanded": "false",
    });
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      openMenu(btn, [
        { label: t("menu.edit"), onSelect: onEdit },
        { label: t("menu.move"), onSelect: onMove },
        { label: t("menu.delete"), onSelect: onDelete, danger: true },
      ]);
    });
    return btn;
  }

  window.createCardMenuButton = createCardMenuButton;
  window.openPopupMenu = openMenu; // (anchorButton, [{ label, onSelect, danger }], ariaLabel)
})();
