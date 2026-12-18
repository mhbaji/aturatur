// Dashboard sections of the home page: status summary and nearest deadlines.
(function () {
  const { t, formatDay } = window.i18n;
  const { h } = window.dom;

  function ymdToUTC(s) {
    const [y, m, d] = s.split("-").map(Number);
    return Date.UTC(y, m - 1, d);
  }

  // whole days from today until `due` (negative = overdue); both are plain calendar days
  function daysUntil(due) {
    return Math.round((ymdToUTC(due) - ymdToUTC(window.todayString())) / 86400000);
  }

  function dueText(due) {
    const n = daysUntil(due);
    if (n < 0) return t("dash.overdue", { count: -n });
    if (n === 0) return t("dash.today");
    if (n === 1) return t("dash.tomorrow");
    return t("dash.in_days", { count: n });
  }

  // ---------- summary ----------

  function tile(status, count, total) {
    const pct = total > 0 ? Math.round((count / total) * 100) : 0;
    return h("div", { class: "stat-tile stat-" + status },
      h("div", { class: "stat-num", text: String(count) }),
      h("div", { class: "stat-label", text: t("status." + status) }),
      h("div", { class: "stat-bar", "aria-hidden": "true" }, h("div", { class: "stat-fill", style: "width:" + pct + "%" })));
  }

  function group(titleKey, counts, statuses) {
    return h("div", { class: "stat-group" },
      h("h4", { class: "stat-title" },
        t(titleKey), " ", h("span", { class: "muted", text: "· " + t("dash.total", { count: counts.total }) })),
      h("div", { class: "stat-tiles" }, statuses.map((s) => tile(s, counts[s], counts.total))));
  }

  function renderSummary(summary) {
    return h("section", { class: "dash-section", "aria-label": t("dash.summary") },
      h("h3", { class: "dash-title", text: t("dash.summary") }),
      h("div", { class: "stat-groups" },
        group("dash.cards", summary.cards, ["not_started", "in_progress", "on_hold", "done"]),
        group("dash.items", summary.items, ["not_started", "in_progress", "done"])));
  }

  // ---------- deadlines ----------

  function deadlineRow(d) {
    const n = daysUntil(d.due_date);
    const where = d.kind === "item"
      ? d.card_title + " · " + d.board_title + " › " + d.list_title
      : d.board_title + " › " + d.list_title;
    return h("li", {},
      h("a", { class: "deadline", href: "#/board/" + d.board_id + "/card/" + d.card_id },
        h("div", { class: "deadline-main" },
          h("span", { class: "deadline-title", text: d.title }),
          h("span", { class: "muted small deadline-where", text: where })),
        h("div", { class: "deadline-due" + (n < 0 ? " is-overdue" : n <= 2 ? " is-soon" : "") },
          h("span", { text: dueText(d.due_date) }),
          h("span", { class: "small", text: formatDay(d.due_date) }))));
  }

  function deadlineColumn(titleKey, rows) {
    return h("div", { class: "deadline-col" },
      h("h4", { class: "stat-title", text: t(titleKey) }),
      rows.length
        ? h("ul", { class: "deadline-list" }, rows.map(deadlineRow))
        : h("p", { class: "muted small", text: t("dash.no_deadlines") }));
  }

  function renderDeadlines(data) {
    return h("section", { class: "dash-section", "aria-label": t("dash.deadlines") },
      h("h3", { class: "dash-title", text: t("dash.deadlines") }),
      h("div", { class: "deadline-cols" },
        deadlineColumn("dash.cards", data.cards),
        deadlineColumn("dash.items", data.items)));
  }

  window.dashboard = { renderSummary, renderDeadlines, daysUntil };
})();
