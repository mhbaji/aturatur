// Home view = dashboard: board grid, status summary and nearest deadlines.
(function () {
  const { t } = window.i18n;
  const { h, reportError, confirmDialog, editInline, addForm, showError } = window.dom;

  async function showBoards(view, isCurrent) {
    document.title = t("app.name");
    view.replaceChildren(h("p", { class: "muted", text: t("common.loading") }));

    // Boards are essential; the dashboard parts and the last-opened mark are optional extras.
    const range = window.timeline.initialRange();
    const [boardsRes, summaryRes, deadlinesRes, settingsRes, timelineRes] = await Promise.allSettled([
      window.api.get("/api/boards"),
      window.api.get("/api/dashboard/summary"),
      window.api.get("/api/dashboard/deadlines"),
      window.api.get("/api/settings"),
      window.api.get("/api/dashboard/timeline?from=" + range.from + "&to=" + range.to),
    ]);
    if (!isCurrent()) return;
    if (boardsRes.status === "rejected") {
      showError(view, boardsRes.reason, () => showBoards(view, isCurrent));
      return;
    }
    const boards = boardsRes.value;
    const lastBoardId = settingsRes.status === "fulfilled" ? settingsRes.value.last_board_id : null;

    const grid = h("div", { class: "board-grid" });
    const empty = h("p", { class: "muted", text: t("boards.empty") });

    function syncEmpty() { empty.hidden = grid.querySelector(".board-tile") !== null; }

    function renderTile(board) {
      const title = h("span", { class: "tile-title", text: board.title });
      const link = h("a", { class: "tile-link", href: "#/board/" + board.id }, title,
        board.id === lastBoardId ? h("span", { class: "tile-last", text: t("boards.last_opened") }) : null);

      const rename = h("button", {
        class: "icon-btn", type: "button", text: "✎",
        title: t("boards.rename"), "aria-label": t("boards.rename"),
        onClick: () => editInline(title, {
          value: board.title, max: 200,
          onSave: async (value) => {
            try {
              const updated = await window.api.patch("/api/boards/" + board.id, { title: value });
              board.title = updated.title;
            } catch (err) { reportError(err); }
            title.textContent = board.title;
          },
        }),
      });
      const remove = h("button", {
        class: "icon-btn", type: "button", text: "✕",
        title: t("boards.delete"), "aria-label": t("boards.delete"),
        onClick: async () => {
          if (!(await confirmDialog(t("boards.delete_confirm", { title: board.title })))) return;
          try {
            await window.api.del("/api/boards/" + board.id);
            tile.remove();
            syncEmpty();
          } catch (err) { reportError(err); }
        },
      });

      const tile = h("div", { class: "board-tile" }, link, h("div", { class: "tile-actions" }, rename, remove));
      return tile;
    }

    boards.forEach((b) => grid.append(renderTile(b)));

    const form = addForm({
      triggerLabel: t("boards.add"),
      placeholder: t("boards.name_placeholder"),
      submitLabel: t("boards.create"),
      max: 200,
      onSubmit: async (title) => {
        const board = await window.api.post("/api/boards", { title });
        grid.append(renderTile(board));
        syncEmpty();
      },
    });

    const sections = [];
    if (timelineRes.status === "fulfilled") sections.push(window.timeline.renderTimeline(timelineRes.value));
    else window.dom.reportError(timelineRes.reason);
    if (summaryRes.status === "fulfilled") sections.push(window.dashboard.renderSummary(summaryRes.value));
    else window.dom.reportError(summaryRes.reason);
    if (deadlinesRes.status === "fulfilled") sections.push(window.dashboard.renderDeadlines(deadlinesRes.value));

    view.replaceChildren(
      h("h2", { class: "view-title", text: t("boards.title") }),
      empty,
      grid,
      h("div", { class: "new-board" }, form),
      ...sections);
    syncEmpty();
  }

  window.showBoards = showBoards;
})();
