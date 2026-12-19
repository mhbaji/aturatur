// Dashboard timeline: one row per scheduled card (bar from start to due date),
// checklist items as collapsible sub-rows. Shows today ±10 days at first and
// scrolls sideways; more days are loaded from the server near either edge.
(function () {
  const { t, formatDay } = window.i18n;
  const { h, reportError } = window.dom;

  const DAY = 86400000;
  const LABEL_W = 220; // px, sticky label column
  const VISIBLE_DAYS = 21; // today ±10
  const MIN_DAY_W = 32;
  const BUFFER = 30; // days loaded on each side of today at first
  const STEP = 30; // days added when scrolling near an edge
  const EDGE = 5; // "near an edge" = this many days from it
  const MAX_SPAN = 360; // keep below the server's limit

  const toMs = (s) => { const [y, m, d] = s.split("-").map(Number); return Date.UTC(y, m - 1, d); };
  const fromMs = (ms) => new Date(ms).toISOString().slice(0, 10);
  const addDays = (s, n) => fromMs(toMs(s) + n * DAY);
  const diffDays = (a, b) => Math.round((toMs(a) - toMs(b)) / DAY);

  const monthFmt = new Intl.DateTimeFormat("id-ID", { month: "long", year: "numeric", timeZone: "UTC" });
  const weekdayFmt = new Intl.DateTimeFormat("id-ID", { weekday: "narrow", timeZone: "UTC" });

  // Where a card or item bar sits in the window. Start falls back to the due
  // date; a missing due date means "still open" (or one day, once finished).
  function span(entry, from, days) {
    const lo = entry.start_date || entry.due_date;
    let hi = entry.due_date;
    let open = false;
    if (!hi) {
      if (entry.status === "done") hi = lo;
      else { hi = addDays(from, days - 1); open = true; }
    }
    const a = diffDays(lo, from);
    const b = diffDays(hi, from);
    return {
      first: Math.max(a, 0), last: Math.min(b, days - 1), open,
      clipL: a < 0, clipR: !open && b > days - 1, lo, hi,
    };
  }

  // Anything with a start or a due date is scheduled work, so it is drawn blue: a card
  // whose start is still ahead (or that has only a due date) must not look greyed out.
  // The real status stays in the tooltip and the screen-reader text.
  const look = (status) => (status === "not_started" ? "in_progress" : status);

  function barTitle(entry, s) {
    const end = entry.due_date ? formatDay(s.hi) : t("timeline.no_due");
    return (entry.title || entry.text) + ": " + formatDay(s.lo) + " – " + end + " · " + t("status." + entry.status);
  }

  function renderTimeline(initial) {
    const today = window.todayString();
    const state = {
      from: initial.from, to: initial.to,
      cards: initial.cards, unscheduled: initial.unscheduled, truncated: initial.truncated,
      expanded: new Set(), dayW: 0, loading: false,
    };

    const scroller = h("div", { class: "tl-scroll", tabindex: "0", role: "region", "aria-label": t("timeline.region") });
    const notes = h("div", { class: "tl-notes" });
    const todayBtn = h("button", { class: "btn", type: "button", text: t("timeline.today"), onClick: () => centerToday(true) });
    const legend = h("div", { class: "tl-legend", "aria-hidden": "true" },
      ["in_progress", "done", "on_hold"].map((s) =>
        h("span", { class: "tl-legend-item" }, h("span", { class: "tl-swatch st-" + s }), t("status." + s))));
    const section = h("section", { class: "dash-section tl-section", "aria-label": t("timeline.title") },
      h("div", { class: "tl-head" },
        h("h3", { class: "dash-title", text: t("timeline.title") }),
        h("div", { class: "tl-tools" }, legend, todayBtn)),
      scroller, notes);

    function days() { return diffDays(state.to, state.from) + 1; }

    // ----- one row -----

    function bar(entry, s, cls, href) {
      const el = h("a", {
        class: "tl-bar st-" + look(entry.status) + cls + (s.open ? " is-open" : "") + (s.clipL ? " clip-l" : "") + (s.clipR ? " clip-r" : ""),
        style: "grid-column:" + (s.first + 2) + " / " + (s.last + 3),
        href, tabindex: "-1", "aria-hidden": "true", title: barTitle(entry, s),
      });
      return el;
    }

    function cardRow(c) {
      const s = c.start_date || c.due_date ? span(c, state.from, days()) : null;
      const href = "#/board/" + c.board_id + "/card/" + c.id;
      const open = state.expanded.has(c.id);
      const toggle = c.items.length
        ? h("button", {
          class: "tl-toggle", type: "button", "data-card": c.id, "aria-expanded": open ? "true" : "false",
          "aria-label": open ? t("timeline.hide_items") : t("timeline.show_items", { count: c.items.length }),
          title: open ? t("timeline.hide_items") : t("timeline.show_items", { count: c.items.length }),
          onClick: () => toggleItems(c.id),
        }, h("span", { "aria-hidden": "true", text: open ? "▾" : "▸" }), h("span", { class: "tl-count", text: String(c.items.length) }))
        : h("span", { class: "tl-toggle-gap" });
      const label = h("div", { class: "tl-label" }, toggle,
        h("a", { class: "tl-name", href },
          h("span", { class: "tl-title", text: c.title }),
          h("span", { class: "tl-where muted small", text: c.board_title + " › " + c.list_title })));
      const rows = [h("div", { class: "tl-row" }, label, s ? bar(c, s, "", href) : null)];
      if (open) {
        for (const it of c.items) {
          const is = span(it, state.from, days());
          rows.push(h("div", { class: "tl-row tl-item-row" },
            h("div", { class: "tl-label tl-item-label" },
              h("span", { class: "tl-dot st-" + look(it.status), "aria-hidden": "true" }),
              h("a", { class: "tl-name", href },
                h("span", { class: "tl-title", text: it.text }),
                h("span", { class: "visually-hidden", text: " (" + t("status." + it.status) + ")" }))),
            bar({ ...it, title: it.text }, is, " tl-bar-item", href)));
        }
      }
      return rows;
    }

    // ----- whole grid -----

    function render() {
      const n = days();
      const w = state.dayW;
      const header = [];

      // months: one cell per run of days in the same month
      const months = [];
      for (let i = 0; i < n; i++) {
        const ms = toMs(state.from) + i * DAY;
        const key = fromMs(ms).slice(0, 7);
        const last = months[months.length - 1];
        if (last && last.key === key) last.end = i;
        else months.push({ key, start: i, end: i, ms });
      }
      const monthRow = h("div", { class: "tl-row tl-head-row tl-month-row" },
        h("div", { class: "tl-label tl-corner" }),
        months.map((m) => h("div", {
          class: "tl-month", style: "grid-column:" + (m.start + 2) + " / " + (m.end + 3),
        }, h("span", { class: "tl-month-name", text: monthFmt.format(new Date(m.ms)) }))));
      const dayCells = [];
      const weekends = [];
      for (let i = 0; i < n; i++) {
        const ms = toMs(state.from) + i * DAY;
        const dow = new Date(ms).getUTCDay();
        const isToday = fromMs(ms) === today;
        if (dow === 0 || dow === 6) weekends.push(h("div", { class: "tl-weekend", style: "left:" + i * w + "px;width:" + w + "px" }));
        dayCells.push(h("div", { class: "tl-day" + (isToday ? " is-today" : ""), "aria-label": formatDay(fromMs(ms)) },
          h("span", { class: "tl-day-n", text: String(new Date(ms).getUTCDate()) }),
          h("span", { class: "tl-day-w", text: weekdayFmt.format(new Date(ms)) })));
      }
      const dayRow = h("div", { class: "tl-row tl-head-row tl-day-row" }, h("div", { class: "tl-label tl-corner" }), dayCells);
      header.push(monthRow, dayRow);

      const todayIdx = diffDays(today, state.from);
      const grid = h("div", {
        class: "tl-grid",
        style: "--tl-label:" + LABEL_W + "px;--tl-day:" + w + "px;--tl-n:" + n + ";width:" + (LABEL_W + n * w) + "px",
      },
        h("div", { class: "tl-bg", "aria-hidden": "true" }, weekends),
        todayIdx >= 0 && todayIdx < n
          ? h("div", { class: "tl-todayline", "aria-hidden": "true", style: "left:" + (LABEL_W + todayIdx * w + w / 2) + "px" })
          : null,
        header,
        state.cards.flatMap(cardRow));
      scroller.replaceChildren(grid);

      const messages = [];
      if (state.cards.length === 0) messages.push(t("timeline.empty"));
      if (state.unscheduled > 0) messages.push(t("timeline.unscheduled", { count: state.unscheduled }));
      if (state.truncated) messages.push(t("timeline.truncated"));
      notes.replaceChildren(...messages.map((text) => h("p", { class: "muted small", text })));
    }

    function toggleItems(cardID) {
      if (state.expanded.has(cardID)) state.expanded.delete(cardID);
      else state.expanded.add(cardID);
      const left = scroller.scrollLeft;
      const top = scroller.scrollTop;
      render();
      scroller.scrollLeft = left;
      scroller.scrollTop = top;
      const again = scroller.querySelector('.tl-toggle[data-card="' + cardID + '"]');
      if (again) again.focus({ preventScroll: true });
    }

    // ----- scrolling and loading more days -----

    function centerToday(smooth) {
      const idx = diffDays(today, state.from);
      const left = idx * state.dayW + state.dayW / 2 - (scroller.clientWidth - LABEL_W) / 2;
      scroller.scrollTo({ left: Math.max(0, left), behavior: smooth ? "smooth" : "auto" });
    }

    async function extend(side) {
      if (state.loading || days() + STEP > MAX_SPAN) return;
      state.loading = true;
      const from = side === "left" ? addDays(state.from, -STEP) : state.from;
      const to = side === "right" ? addDays(state.to, STEP) : state.to;
      try {
        const data = await window.api.get("/api/dashboard/timeline?from=" + from + "&to=" + to);
        if (!section.isConnected) return;
        const keep = scroller.scrollLeft;
        Object.assign(state, { from: data.from, to: data.to, cards: data.cards, unscheduled: data.unscheduled, truncated: data.truncated });
        render();
        scroller.scrollLeft = keep + (side === "left" ? STEP * state.dayW : 0);
      } catch (err) {
        reportError(err);
      } finally {
        state.loading = false;
      }
    }

    let ticking = false;
    scroller.addEventListener("scroll", () => {
      if (ticking || state.loading) return;
      ticking = true;
      requestAnimationFrame(() => {
        ticking = false;
        const firstVisible = Math.floor(scroller.scrollLeft / state.dayW);
        const lastVisible = Math.ceil((scroller.scrollLeft + scroller.clientWidth - LABEL_W) / state.dayW);
        if (firstVisible < EDGE) extend("left");
        else if (lastVisible > days() - EDGE) extend("right");
      });
    });

    // Day width needs the real container width, so layout waits until it is in the page.
    requestAnimationFrame(() => {
      const avail = scroller.clientWidth - LABEL_W;
      state.dayW = Math.max(MIN_DAY_W, Math.floor(avail / VISIBLE_DAYS));
      render();
      centerToday(false);
    });

    return section;
  }

  // The window the first request should ask for.
  function initialRange() {
    const today = window.todayString();
    return { from: addDays(today, -BUFFER), to: addDays(today, BUFFER) };
  }

  window.timeline = { renderTimeline, initialRange };
})();
