// Board view: lists side by side, each with its cards.
(function () {
  const { t } = window.i18n;
  const { h, reportError, confirmDialog, editInline, addForm, showError } = window.dom;
  const api = window.api;

  // Shared state of the board on screen (labels, card objects, helpers). Set in showBoard.
  let ctx = null;

  function makeCtx(boardId, labels) {
    const c = {
      boardId,
      labels,
      cards: new Map(), // card id -> card object shared with the modal
      root: null, // the .lists container
      cardEl: (id) => c.root.querySelector('.card[data-id="' + id + '"]'),
      refreshCard(card) {
        const old = c.cardEl(card.id);
        if (old) old.replaceWith(renderCard(card));
      },
      refreshAllCards() { for (const card of c.cards.values()) c.refreshCard(card); },
      dropLabelFromCards(labelId) {
        for (const card of c.cards.values()) card.label_ids = card.label_ids.filter((id) => id !== labelId);
      },
      removeCard(id) {
        const el = c.cardEl(id);
        c.cards.delete(id);
        if (!el) return;
        const listEl = el.closest(".list");
        el.remove();
        if (listEl) listEl.updateCount();
      },
      listTitle(id) {
        const el = c.cardEl(id);
        const listEl = el && el.closest(".list");
        return listEl ? listEl.querySelector(".list-title").textContent : "";
      },
    };
    return c;
  }

  function todayString() {
    const d = new Date();
    return d.getFullYear() + "-" + String(d.getMonth() + 1).padStart(2, "0") + "-" + String(d.getDate()).padStart(2, "0");
  }
  window.todayString = todayString; // also used by the card dialog

  function renderBadges(card) {
    const badges = [];
    if (card.on_hold && !card.done) {
      badges.push(h("span", { class: "badge badge-hold", title: t("status.on_hold"), text: "⏸ " + t("status.on_hold") }));
    }
    if (card.start_date || card.due_date) {
      const fmt = window.i18n.formatDay;
      const overdue = card.due_date && card.due_date < todayString();
      let text, title;
      if (card.start_date && card.due_date) {
        text = fmt(card.start_date) + " – " + fmt(card.due_date);
        title = t("cards.range", { start: fmt(card.start_date), due: fmt(card.due_date) });
      } else if (card.due_date) {
        text = fmt(card.due_date);
        title = t("cards.due", { date: text });
      } else {
        text = t("cards.start_short", { date: fmt(card.start_date) });
        title = t("cards.start", { date: fmt(card.start_date) });
      }
      badges.push(h("span", { class: "badge badge-due" + (overdue ? " is-overdue" : ""), title, text }));
    }
    if (card.checklist_total > 0) {
      const params = { done: card.checklist_done, total: card.checklist_total };
      badges.push(h("span", {
        class: "badge badge-check" + (params.done === params.total ? " is-complete" : ""),
        title: t("cards.checklist_badge", params), text: "☑ " + params.done + "/" + params.total,
      }));
    }
    if (card.attachment_count > 0) {
      badges.push(h("span", { class: "badge", title: t("cards.attachments", { count: card.attachment_count }), text: "📎 " + card.attachment_count }));
    }
    if (card.description) badges.push(h("span", { class: "badge", title: t("cards.has_description"), text: "≡" }));
    return badges;
  }

  // After a card was moved to another list/board: other board -> drop it here; same board -> redraw.
  function afterMove(res, targetBoard) {
    if (res.board_changed) ctx.removeCard(res.card.id);
    else window.reloadView();
  }

  function renderCard(card) {
    ctx.cards.set(card.id, card);
    const open = () => window.openCardModal(card, ctx);

    const title = h("span", { class: "card-title", text: card.title, tabindex: "0", role: "button" });
    title.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); open(); } });

    const remove = window.createCardMenuButton({
      onEdit: open,
      onMove: () => window.openMoveDialog(card, ctx, afterMove),
      onDelete: async () => {
        if (!(await confirmDialog(t("cards.delete_confirm", { title: card.title })))) return;
        try {
          await api.del("/api/cards/" + card.id);
          ctx.removeCard(card.id);
        } catch (err) { reportError(err); }
      },
    });

    const pills = card.label_ids.map((id) => ctx.labels.find((l) => l.id === id)).filter(Boolean);
    const badges = renderBadges(card);
    const el = h("div", { class: "card" + (card.done ? " is-done" : ""), "data-id": card.id },
      pills.length
        ? h("div", { class: "card-labels" }, pills.map((l) => h("span", { class: "label-pill", style: "background:" + l.color, title: l.name })))
        : null,
      h("div", { class: "card-main" }, title, remove),
      badges.length ? h("div", { class: "card-badges" }, badges) : null);
    el.addEventListener("click", (e) => {
      if (e.target.closest("button, input")) return;
      open();
    });
    window.dnd.makeCardDraggable(el);
    return el;
  }

  function renderList(list, onRemoved) {
    const cardsEl = h("div", { class: "cards" });
    const count = h("span", { class: "list-count" });
    const title = h("h3", { class: "list-title", text: list.title, tabindex: "0", role: "button", title: t("common.click_to_rename") });

    function updateCount() { count.textContent = String(cardsEl.children.length); }

    function addCard(card) {
      cardsEl.append(renderCard(card));
      updateCount();
    }
    list.cards.forEach(addCard);

    function startEdit() {
      editInline(title, {
        value: list.title, max: 200,
        onSave: async (value) => {
          try {
            const updated = await api.patch("/api/lists/" + list.id, { title: value });
            list.title = updated.title;
          } catch (err) { reportError(err); }
          title.textContent = list.title;
        },
      });
    }
    title.addEventListener("click", startEdit);
    title.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); startEdit(); } });

    const remove = h("button", {
      class: "icon-btn", type: "button", text: "✕",
      title: t("lists.delete"), "aria-label": t("lists.delete"),
      onClick: async () => {
        const message = t("lists.delete_confirm", { title: list.title, count: cardsEl.children.length });
        if (!(await confirmDialog(message))) return;
        try {
          await api.del("/api/lists/" + list.id);
          el.querySelectorAll(".card").forEach((c) => ctx.cards.delete(Number(c.dataset.id)));
          el.remove();
          onRemoved();
        } catch (err) { reportError(err); }
      },
    });

    const form = addForm({
      triggerLabel: t("cards.add"),
      placeholder: t("cards.name_placeholder"),
      submitLabel: t("cards.create"),
      max: 500,
      multiline: true,
      onSubmit: async (value) => addCard(await api.post("/api/lists/" + list.id + "/cards", { title: value })),
    });

    const el = h("section", { class: "list", "data-id": list.id },
      h("header", { class: "list-header" }, title, count, remove),
      cardsEl,
      form);
    el.updateCount = updateCount;
    window.dnd.makeListDraggable(el);
    return el;
  }

  // Remember the open board so the app reopens it next time (stored in the database).
  let rememberedBoard = null;
  function rememberBoard(id) {
    if (rememberedBoard === id) return;
    rememberedBoard = id;
    api.put("/api/settings", { last_board_id: id }).catch(() => {});
  }

  async function showBoard(view, id, isCurrent, openCardId) {
    view.replaceChildren(h("p", { class: "muted", text: t("common.loading") }));

    let full;
    try {
      full = await api.get("/api/boards/" + id);
    } catch (err) {
      if (isCurrent()) showError(view, err, () => showBoard(view, id, isCurrent, openCardId));
      return;
    }
    if (!isCurrent()) return;

    const board = full.board;
    ctx = makeCtx(board.id, full.labels);
    document.title = board.title + " · " + t("app.name");

    const title = h("h2", { class: "view-title editable", text: board.title, tabindex: "0", role: "button", title: t("common.click_to_rename") });
    function startEdit() {
      editInline(title, {
        value: board.title, max: 200,
        onSave: async (value) => {
          try {
            const updated = await api.patch("/api/boards/" + board.id, { title: value });
            board.title = updated.title;
            document.title = board.title + " · " + t("app.name");
          } catch (err) { reportError(err); }
          title.textContent = board.title;
        },
      });
    }
    title.addEventListener("click", startEdit);
    title.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); startEdit(); } });

    const remove = h("button", {
      class: "btn danger-outline", type: "button", text: t("boards.delete"),
      onClick: async () => {
        if (!(await confirmDialog(t("boards.delete_confirm", { title: board.title })))) return;
        try {
          await api.del("/api/boards/" + board.id);
          location.hash = "#/";
        } catch (err) { reportError(err); }
      },
    });

    const lists = h("div", { class: "lists" });
    rememberBoard(board.id);
    const addListForm = addForm({
      triggerLabel: t("lists.add"),
      placeholder: t("lists.name_placeholder"),
      submitLabel: t("lists.create"),
      max: 200,
      onSubmit: async (value) => {
        const list = await api.post("/api/boards/" + board.id + "/lists", { title: value });
        list.cards = list.cards || [];
        addListWrap.before(renderList(list, () => {}));
      },
    });
    const addListWrap = h("div", { class: "add-list" }, addListForm);

    ctx.root = lists;
    full.lists.forEach((l) => lists.append(renderList(l, () => {})));
    lists.append(addListWrap);
    window.dnd.attachBoard(lists);

    // Activity log of the board: hidden until the button is pressed, loaded fresh each time.
    const boardLog = window.createActivityLog({ url: "/api/boards/" + board.id + "/activity", showContext: true });
    const logPanel = h("section", { class: "board-log", hidden: true, "aria-label": t("log.title") },
      h("h3", { class: "board-log-title", text: t("log.title") }), boardLog.el);
    const logBtn = h("button", {
      class: "btn", type: "button", "aria-expanded": "false", text: t("log.show"),
      onClick: () => {
        const open = logPanel.hidden;
        logPanel.hidden = !open;
        logBtn.setAttribute("aria-expanded", open ? "true" : "false");
        logBtn.textContent = open ? t("log.hide") : t("log.show");
        if (open) { boardLog.reload(); logPanel.scrollIntoView({ block: "nearest" }); }
      },
    });

    view.replaceChildren(
      h("div", { class: "board-head" },
        h("a", { class: "back-link", href: "#/", text: t("boards.back") }),
        title,
        window.createSearch(ctx),
        logBtn,
        remove),
      lists,
      logPanel);

    // Coming from a dashboard deadline: open that card, then drop it from the address
    // so a refresh or "back" does not reopen it.
    if (openCardId) {
      history.replaceState(null, "", "#/board/" + board.id);
      const card = ctx.cards.get(openCardId);
      if (card) window.openCardModal(card, ctx);
      else window.dom.toast(window.i18n.errorText("card_not_found"));
    }
  }

  window.showBoard = showBoard;
})();
