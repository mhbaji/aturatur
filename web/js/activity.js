// Activity log view, shared by the board page and the card modal.
//
//   const log = window.createActivityLog({ url: "/api/cards/5/activity", showContext: false });
//   container.append(log.el); log.reload();
//
// The server stores what happened (action + subject + detail); the sentence is built here
// from the `log.<action>` templates in lang/id.js. Detail can hold several values joined by U+001F.
(function () {
  "use strict";
  const { h } = window.dom;
  const { t } = window.i18n;
  const api = window.api;

  const timeFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
  const SEP = "\u001f";

  function when(iso) {
    const d = new Date(iso);
    return Number.isNaN(d.getTime()) ? iso : timeFmt.format(d);
  }

  // "2026-12-01␟2026-12-10" -> "mulai 1 Des 2026, tenggat 10 Des 2026"
  function datesText(detail) {
    const [start, due] = detail.split(SEP);
    const parts = [];
    if (start) parts.push(t("log.start", { date: window.i18n.formatDay(start) }));
    if (due) parts.push(t("log.due", { date: window.i18n.formatDay(due) }));
    return parts.length ? parts.join(", ") : t("log.no_dates");
  }

  // The sentence for one log line.
  function sentence(a) {
    const p = a.detail.split(SEP);
    const params = { subject: a.subject, a: p[0] || "", b: p[1] || "", c: p[2] || "", d: p[3] || "", n: p[1] || "" };
    if (a.action === "card_dates" || a.action === "item_dates") params.dates = datesText(a.detail);
    const key = "log." + a.action;
    const text = t(key, params);
    return text === key ? a.action + ": " + a.subject : text; // an unknown action from a newer database
  }

  function createActivityLog({ url, showContext }) {
    const list = h("ol", { class: "log-list" });
    const empty = h("p", { class: "muted small log-empty", text: t("log.empty"), hidden: true });
    const more = h("button", { class: "btn small log-more", type: "button", text: t("log.more"), hidden: true });
    const el = h("div", { class: "activity-log" }, empty, list, more);
    let lastId = 0;
    let busy = false;

    function lines(items) {
      return items.map((a) => {
        const row = h("li", { class: "log-line" },
          h("time", { class: "log-time", datetime: a.created_at, text: when(a.created_at) }),
          h("span", { class: "log-text", text: sentence(a) }));
        if (showContext && a.context) row.querySelector(".log-text").append(" ", h("span", { class: "log-ctx muted", text: "· " + a.context }));
        return row;
      });
    }

    async function load(reset) {
      if (busy) return;
      busy = true;
      try {
        const page = await api.get(url + (reset || !lastId ? "" : "?before=" + lastId));
        if (reset) list.replaceChildren();
        list.append(...lines(page.items));
        if (page.items.length) lastId = page.items[page.items.length - 1].id;
        else if (reset) lastId = 0;
        more.hidden = !page.has_more;
        empty.hidden = list.children.length > 0;
      } catch (err) {
        window.dom.reportError(err);
      } finally {
        busy = false;
      }
    }
    more.addEventListener("click", () => load(false));
    return { el, reload: () => load(true) };
  }

  window.createActivityLog = createActivityLog;
})();
