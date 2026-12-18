// "Move card" dialog: pick a board, a list and top/bottom. Works inside the same
// board too. Labels are re-matched in the target board by the server.
(function () {
  const { t } = window.i18n;
  const { h, toast, reportError } = window.dom;
  const api = window.api;

  // onMoved(result, targetBoard) runs after a successful move.
  async function openMoveDialog(card, ctx, onMoved) {
    let boards;
    try {
      boards = await api.get("/api/boards");
    } catch (err) { reportError(err); return; }
    if (boards.length === 0) return;

    const boardSel = h("select", { class: "select", id: "move-board", "aria-label": t("move.board") },
      boards.map((b) => h("option", { value: b.id, text: b.title })));
    const listSel = h("select", { class: "select", id: "move-list", "aria-label": t("move.list") });
    const placeSel = h("select", { class: "select", id: "move-place", "aria-label": t("move.place") },
      h("option", { value: "bottom", text: t("move.bottom") }),
      h("option", { value: "top", text: t("move.top") }));
    const note = h("p", { class: "muted small move-note" });
    const submit = h("button", { class: "btn primary", value: "ok", text: t("move.submit") });

    boardSel.value = String(ctx.boardId);
    let target = null; // full board data of the selected board
    let loadToken = 0;

    // Labels of this card that the target board does not have yet (same name + colour).
    function missingLabels() {
      if (!target || target.board.id === ctx.boardId) return 0;
      const mine = card.label_ids.map((id) => ctx.labels.find((l) => l.id === id)).filter(Boolean);
      const key = (l) => l.name + "\u0000" + l.color.toLowerCase();
      const have = new Set(target.labels.map(key));
      return new Set(mine.map(key).filter((k) => !have.has(k))).size;
    }

    function refreshNote() {
      const n = missingLabels();
      note.textContent = n > 0 ? t("move.labels_note", { count: n }) : "";
    }

    async function loadBoard() {
      const mine = ++loadToken;
      submit.disabled = true;
      listSel.replaceChildren();
      let full;
      try {
        full = await api.get("/api/boards/" + boardSel.value);
      } catch (err) { if (mine === loadToken) reportError(err); return; }
      if (mine !== loadToken) return;
      target = full;
      for (const l of full.lists) listSel.append(h("option", { value: l.id, text: l.title }));
      if (full.lists.length === 0) {
        listSel.append(h("option", { value: "", text: t("move.no_lists") }));
      } else if (full.board.id === ctx.boardId) {
        const cur = ctx.cardEl(card.id);
        const curList = cur && cur.closest(".list");
        if (curList) listSel.value = String(curList.dataset.id || listSel.value);
      }
      submit.disabled = full.lists.length === 0;
      refreshNote();
    }
    boardSel.addEventListener("change", loadBoard);

    const form = h("form", { method: "dialog" },
      h("h2", { class: "help-title", text: t("move.title") }),
      h("p", { class: "muted small", text: card.title }),
      h("label", { class: "field" }, h("span", { text: t("move.board") }), boardSel),
      h("label", { class: "field" }, h("span", { text: t("move.list") }), listSel),
      h("label", { class: "field" }, h("span", { text: t("move.place") }), placeSel),
      note,
      h("div", { class: "row end" },
        h("button", { class: "btn", value: "cancel", text: t("common.cancel"), formnovalidate: true }), submit));

    const dialog = h("dialog", { class: "dialog move-dialog" }, form);
    dialog.addEventListener("close", () => dialog.remove());
    form.addEventListener("submit", async (e) => {
      if (dialog.returnValue === "cancel" || e.submitter?.value === "cancel") return;
      e.preventDefault();
      const listId = Number(listSel.value);
      if (!listId) return;
      submit.disabled = true;
      try {
        const res = await api.post("/api/cards/" + card.id + "/transfer", { list_id: listId, place: placeSel.value });
        const boardTitle = target.board.title;
        dialog.close();
        toast(t("move.moved", { board: boardTitle }), "info");
        onMoved(res, target.board);
      } catch (err) {
        submit.disabled = false;
        reportError(err);
      }
    });
    document.body.append(dialog);
    dialog.showModal();
    loadBoard();
  }

  window.openMoveDialog = openMoveDialog;
})();
