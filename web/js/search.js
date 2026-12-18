// Board search box with a live results list. Opens the chosen card's dialog.
(function () {
  const { t } = window.i18n;
  const { h, reportError } = window.dom;

  // Text with every case-insensitive match of q wrapped in <mark> (built from nodes, never innerHTML).
  function highlight(text, q) {
    const out = [];
    const lower = text.toLowerCase();
    const needle = q.toLowerCase();
    // toLowerCase can change string length for a few exotic characters; skip highlighting then.
    if (!needle || lower.length !== text.length) return [text];
    let from = 0;
    for (;;) {
      const at = lower.indexOf(needle, from);
      if (at < 0) break;
      if (at > from) out.push(text.slice(from, at));
      out.push(h("mark", { text: text.slice(at, at + needle.length) }));
      from = at + needle.length;
    }
    if (from < text.length) out.push(text.slice(from));
    return out;
  }

  function createSearch(ctx) {
    const input = h("input", {
      id: "board-search", class: "search-input", type: "search", maxlength: 100, autocomplete: "off",
      placeholder: t("search.placeholder"), "aria-label": t("search.label"),
    });
    const list = h("ul", { class: "search-results", role: "listbox", hidden: true });
    const wrap = h("div", { class: "search" }, input, list);

    let seq = 0; // guards against out-of-order responses
    let timer = null;
    let rows = [];
    let active = -1;

    function close() {
      list.hidden = true;
      list.replaceChildren();
      rows = [];
      active = -1;
    }

    function setActive(i) {
      rows.forEach((r, n) => r.el.classList.toggle("is-active", n === i));
      active = i;
      if (rows[i]) rows[i].el.scrollIntoView({ block: "nearest" });
    }

    function open(hit) {
      const card = ctx.cards.get(hit.card_id);
      if (!card) return;
      close();
      input.value = "";
      window.openCardModal(card, ctx);
    }

    function render(hits, q) {
      list.replaceChildren();
      rows = [];
      active = -1;
      if (hits.length === 0) {
        list.append(h("li", { class: "search-empty muted", text: t("search.empty") }));
      }
      for (const hit of hits) {
        const el = h("li", { class: "search-item", role: "option" },
          h("div", { class: "search-title" }, highlight(hit.title, q)),
          h("div", { class: "search-meta muted" },
            hit.list_title + (hit.snippet ? " · " : ""),
            hit.snippet ? highlight(hit.snippet, q) : null));
        // mousedown (not click) so the input keeps focus and blur does not close the list first
        el.addEventListener("mousedown", (e) => { e.preventDefault(); open(hit); });
        rows.push({ el, hit });
        list.append(el);
      }
      list.hidden = false;
    }

    async function run() {
      const q = input.value.trim();
      const mine = ++seq;
      if (!q) { close(); return; }
      try {
        const hits = await window.api.get("/api/search?board=" + ctx.boardId + "&q=" + encodeURIComponent(q));
        if (mine === seq) render(hits, q);
      } catch (err) {
        if (mine === seq) { close(); reportError(err); }
      }
    }

    input.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(run, 200); });
    input.addEventListener("blur", () => { seq++; close(); });
    input.addEventListener("keydown", (e) => {
      if (e.key === "ArrowDown" && rows.length) { e.preventDefault(); setActive((active + 1) % rows.length); }
      else if (e.key === "ArrowUp" && rows.length) { e.preventDefault(); setActive((active - 1 + rows.length) % rows.length); }
      else if (e.key === "Enter") {
        e.preventDefault();
        const row = rows[active >= 0 ? active : 0];
        if (row) open(row.hit);
        else { clearTimeout(timer); run(); }
      } else if (e.key === "Escape") {
        e.preventDefault();
        clearTimeout(timer);
        seq++;
        input.value = "";
        close();
        input.blur();
      }
    });
    return wrap;
  }

  window.createSearch = createSearch;
})();
