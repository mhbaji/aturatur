// Card detail dialog: title, labels, schedule, description, attachments and checklists.
//
// `card` is the same object the board view keeps for the card tile, so changes
// made here are written into it and then ctx.refreshCard(card) redraws the tile.
// `ctx` (from board.js): { boardId, labels, refreshCard, refreshAllCards, removeCard, listTitle }
(function () {
  const { t } = window.i18n;
  const { h, reportError, confirmDialog, editInline, addForm } = window.dom;
  const api = window.api;

  const PALETTE = ["#22c55e", "#eab308", "#f97316", "#ef4444", "#a855f7", "#3b82f6", "#06b6d4", "#64748b"];

  // Readable text color (dark or white) for a hex background.
  function textOn(hex) {
    const n = parseInt(hex.slice(1), 16);
    const lum = 0.299 * ((n >> 16) & 255) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255);
    return lum > 160 ? "#1c1e29" : "#ffffff";
  }
  window.labelTextColor = textOn;

  function section(titleKey, ...children) {
    return h("section", { class: "modal-section" }, h("h3", { class: "modal-section-title", text: t(titleKey) }), ...children);
  }

  async function openCardModal(card, ctx) {
    let detail;
    try {
      detail = await api.get("/api/cards/" + card.id);
    } catch (err) {
      reportError(err);
      if (err.code === "card_not_found") ctx.removeCard(card.id);
      return;
    }
    Object.assign(card, detail.card); // fresh label ids, counts, description…
    const checklists = detail.checklists;

    // Recompute checklist counts and redraw the tile.
    function sync() {
      card.checklist_total = checklists.reduce((n, k) => n + k.items.length, 0);
      card.checklist_done = checklists.reduce((n, k) => n + k.items.filter((i) => i.done).length, 0);
      ctx.refreshCard(card);
    }

    async function patchCard(body) {
      try {
        const updated = await api.patch("/api/cards/" + card.id, body);
        for (const key of [...Object.keys(body), "status", "done_at"]) card[key] = updated[key];
        ctx.refreshCard(card);
        return true;
      } catch (err) {
        reportError(err);
        return false;
      }
    }

    // ---------- header ----------
    const titleInput = h("input", { class: "modal-title", maxlength: 500, "aria-label": t("modal.title") });
    titleInput.value = card.title;
    titleInput.addEventListener("keydown", (e) => { if (e.key === "Enter") titleInput.blur(); });
    titleInput.addEventListener("blur", async () => {
      const value = titleInput.value.trim();
      if (!value) { titleInput.value = card.title; return; }
      if (value === card.title) return;
      if (!(await patchCard({ title: value }))) titleInput.value = card.title;
    });
    const closeBtn = h("button", {
      class: "icon-btn", type: "button", text: "✕", title: t("modal.close"), "aria-label": t("modal.close"),
      onClick: () => requestClose(),
    });
    const header = h("header", { class: "modal-header" },
      h("div", { class: "modal-header-main" },
        titleInput,
        h("p", { class: "muted", text: t("modal.in_list", { list: ctx.listTitle(card.id) }) })),
      closeBtn);

    // ---------- labels ----------
    const labelsBox = h("div", { class: "label-box" });
    let labelsOpen = false;
    const labelsSummary = h("span", { class: "label-summary" });
    const labelsCaret = h("span", { "aria-hidden": "true" });
    const labelsToggle = h("button", {
      class: "section-toggle", type: "button", "aria-expanded": "false",
      onClick: () => { labelsOpen = !labelsOpen; renderLabels(); },
    }, t("modal.labels"), " ", labelsCaret);

    function labelEditor(label) {
      let color = label ? label.color : PALETTE[0];
      const name = h("input", { class: "inline-edit", maxlength: 50, placeholder: t("modal.label_name"), "aria-label": t("modal.label_name") });
      name.value = label ? label.name : "";
      const swatches = h("div", { class: "swatches" });
      function drawSwatches() {
        swatches.replaceChildren(...PALETTE.map((c) => h("button", {
          class: "swatch", type: "button", style: "background:" + c,
          "aria-label": c, "aria-pressed": c === color ? "true" : "false",
          onClick: () => { color = c; drawSwatches(); },
        })));
      }
      drawSwatches();

      const save = h("button", { class: "btn primary", type: "submit", text: t("common.save") });
      const cancel = h("button", { class: "btn ghost", type: "button", text: t("common.cancel"), onClick: renderLabels });
      const actions = h("div", { class: "row" }, save, cancel);
      if (label) {
        actions.append(h("button", {
          class: "btn danger-outline", type: "button", text: t("modal.label_delete"),
          onClick: async () => {
            if (!(await confirmDialog(t("modal.label_delete_confirm", { name: label.name || t("modal.label_unnamed") })))) return;
            try {
              await api.del("/api/labels/" + label.id);
              ctx.labels.splice(ctx.labels.indexOf(label), 1);
              ctx.dropLabelFromCards(label.id);
              card.label_ids = card.label_ids.filter((id) => id !== label.id);
              ctx.refreshAllCards();
              renderLabels();
            } catch (err) { reportError(err); }
          },
        }));
      }

      const form = h("form", { class: "label-editor" }, name, swatches, actions);
      form.addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          if (label) {
            const updated = await api.patch("/api/labels/" + label.id, { name: name.value.trim(), color });
            Object.assign(label, updated);
          } else {
            const created = await api.post("/api/boards/" + ctx.boardId + "/labels", { name: name.value.trim(), color });
            ctx.labels.push(created);
          }
          ctx.refreshAllCards();
          renderLabels();
        } catch (err) { reportError(err); }
      });
      form.addEventListener("keydown", (e) => { if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); renderLabels(); } });
      queueMicrotask(() => name.focus());
      return form;
    }

    function renderLabels() {
      labelsBox.replaceChildren();
      labelsBox.hidden = !labelsOpen;
      labelsToggle.setAttribute("aria-expanded", labelsOpen ? "true" : "false");
      labelsCaret.textContent = labelsOpen ? "▾" : "▸";
      labelsSummary.replaceChildren(...ctx.labels.filter((l) => card.label_ids.includes(l.id)).map((l) => h("span", {
        class: "label-tag", style: "background:" + l.color + ";color:" + textOn(l.color), text: l.name || "\u00a0\u00a0\u00a0",
      })));
      for (const label of ctx.labels) {
        const active = card.label_ids.includes(label.id);
        const chip = h("button", {
          class: "label-chip" + (active ? " is-active" : ""), type: "button",
          style: "background:" + label.color + ";color:" + textOn(label.color),
          "aria-pressed": active ? "true" : "false",
          onClick: async () => {
            try {
              if (active) {
                await api.del("/api/cards/" + card.id + "/labels/" + label.id);
                card.label_ids = card.label_ids.filter((id) => id !== label.id);
              } else {
                await api.post("/api/cards/" + card.id + "/labels/" + label.id);
                card.label_ids = [...card.label_ids, label.id];
              }
              ctx.refreshCard(card);
              renderLabels();
            } catch (err) { reportError(err); }
          },
        }, (active ? "✓ " : "") + (label.name || "\u00a0\u00a0\u00a0"));
        const edit = h("button", {
          class: "icon-btn", type: "button", text: "✎", title: t("modal.label_edit"), "aria-label": t("modal.label_edit"),
          onClick: () => row.replaceWith(labelEditor(label)),
        });
        const row = h("div", { class: "label-row" }, chip, edit);
        labelsBox.append(row);
      }
      const add = h("button", {
        class: "add-trigger", type: "button", text: t("modal.label_new"),
        onClick: () => add.replaceWith(labelEditor(null)),
      });
      labelsBox.append(add);
    }
    renderLabels();

    // ---------- schedule (start, due), done, on hold ----------
    const statusChip = h("span", { class: "status-chip" });
    const doneInfo = h("span", { class: "muted small" });
    function showStatus() {
      statusChip.textContent = t("status." + card.status);
      statusChip.className = "status-chip status-" + card.status;
      doneInfo.textContent = card.done && card.done_at ? t("modal.done_at", { date: window.i18n.formatDay(card.done_at.slice(0, 10)) }) : "";
    }
    showStatus();

    function dateField(key, labelKey) {
      const input = h("input", { class: "date-input", type: "date", "aria-label": t(labelKey) });
      input.value = card[key] || "";
      input.addEventListener("change", async () => {
        const ok = await patchCard({ [key]: input.value || null });
        if (!ok) input.value = card[key] || "";
        showStatus();
      });
      const clear = h("button", {
        class: "icon-btn", type: "button", text: "✕", title: t("modal.date_clear"), "aria-label": t("modal.date_clear"),
        onClick: async () => {
          if (!card[key]) return;
          if (await patchCard({ [key]: null })) input.value = "";
          showStatus();
        },
      });
      return h("label", { class: "date-field" }, h("span", { class: "muted small", text: t(labelKey) }), input, clear);
    }

    const doneBox = h("input", { type: "checkbox", checked: card.done, class: "card-check" });
    doneBox.addEventListener("change", async () => {
      if (!(await patchCard({ done: doneBox.checked }))) doneBox.checked = card.done;
      showStatus();
    });
    const holdBox = h("input", { type: "checkbox", checked: card.on_hold, class: "card-check" });
    holdBox.addEventListener("change", async () => {
      if (!(await patchCard({ on_hold: holdBox.checked }))) holdBox.checked = card.on_hold;
      showStatus();
    });
    const dueRow = h("div", { class: "schedule" },
      h("div", { class: "row wrap" }, dateField("start_date", "modal.start"), dateField("due_date", "modal.due")),
      h("div", { class: "row wrap" },
        h("label", { class: "inline-label" }, doneBox, " ", t("modal.done")),
        h("label", { class: "inline-label" }, holdBox, " ", t("modal.on_hold")),
        statusChip, doneInfo));

    // ---------- description ----------
    const descriptionEditor = window.createDescriptionEditor({
      value: card.description, max: 20000, label: t("modal.description"),
      onSave: (text) => patchCard({ description: text }),
    });
    const editors = [descriptionEditor];

    // ---------- attachments (files and links) ----------
    const attachmentsBox = window.createAttachmentsSection(card, detail.attachments || [], () => {
      card.attachment_count = (detail.attachments || []).length;
      ctx.refreshCard(card);
    });

    // ---------- checklists ----------
    const checklistsBox = h("div", { class: "checklists" });
    // checklist id -> controller {k, items, updateProgress, renderItem}; lets an item row move between checklists
    const ctls = new Map();

    function renderChecklist(k) {
      const progressText = h("span", { class: "muted" });
      const bar = h("div", { class: "progress-bar" });
      const items = h("div", { class: "check-items" });

      function updateProgress() {
        const done = k.items.filter((i) => i.done).length;
        progressText.textContent = t("checklist.progress", { done, total: k.items.length });
        bar.style.width = k.items.length ? Math.round((done / k.items.length) * 100) + "%" : "0%";
      }

      // own = the checklist controller the row currently belongs to; it changes when the row is moved
      function renderItem(item, owner) {
        let own = owner;
        const text = h("span", { class: "item-text", text: item.text, tabindex: "0", role: "button", title: t("common.click_to_rename") });
        const check = h("input", { type: "checkbox", class: "card-check", checked: item.done, "aria-label": t("item.done") });
        check.addEventListener("change", async () => {
          const wanted = check.checked;
          try {
            const updated = await api.patch("/api/items/" + item.id, { done: wanted });
            item.done = updated.done;
            item.status = updated.status;
            item.done_at = updated.done_at;
            row.classList.toggle("is-done", item.done);
            own.updateProgress();
            sync();
          } catch (err) { check.checked = !wanted; reportError(err); }
        });
        function startEdit() {
          editInline(text, {
            value: item.text, max: 500, multiline: true,
            onSave: async (value) => {
              try {
                const updated = await api.patch("/api/items/" + item.id, { text: value });
                item.text = updated.text;
              } catch (err) { reportError(err); }
              text.textContent = item.text;
            },
          });
        }
        text.addEventListener("click", startEdit);
        text.addEventListener("keydown", (e) => { if (e.key === "Enter") startEdit(); });
        const remove = h("button", {
          class: "icon-btn", type: "button", text: "✕", title: t("item.delete"), "aria-label": t("item.delete"),
          onClick: async () => {
            try {
              await api.del("/api/items/" + item.id);
              own.k.items.splice(own.k.items.indexOf(item), 1);
              row.remove();
              own.updateProgress();
              sync();
            } catch (err) { reportError(err); }
          },
        });
        // dates: a small summary button that opens two date inputs
        const datesBox = h("div", { class: "item-dates", hidden: true });
        const summary = h("button", { class: "item-dates-btn", type: "button" });
        function showSummary() {
          const fmt = window.i18n.formatDay;
          const parts = [item.start_date && fmt(item.start_date), item.due_date && fmt(item.due_date)].filter(Boolean);
          summary.textContent = parts.length ? "📅 " + parts.join(" – ") : "📅";
          summary.title = t("item.dates");
          summary.setAttribute("aria-label", t("item.dates"));
          const late = item.due_date && !item.done && item.due_date < window.todayString();
          summary.classList.toggle("is-overdue", Boolean(late));
          summary.classList.toggle("is-empty", parts.length === 0);
        }
        function itemDate(key, labelKey) {
          const input = h("input", { class: "date-input", type: "date", "aria-label": t(labelKey) });
          input.value = item[key] || "";
          input.addEventListener("change", async () => {
            try {
              const updated = await api.patch("/api/items/" + item.id, { [key]: input.value || null });
              item[key] = updated[key];
              item.status = updated.status;
            } catch (err) { input.value = item[key] || ""; reportError(err); }
            showSummary();
          });
          return h("label", { class: "date-field" }, h("span", { class: "muted small", text: t(labelKey) }), input);
        }
        datesBox.append(itemDate("start_date", "modal.start"), itemDate("due_date", "modal.due"));
        summary.addEventListener("click", () => { datesBox.hidden = !datesBox.hidden; });
        showSummary();

        // long description: a preview line, a 📝 button, and a panel with the shared Edit/Save editor
        const preview = h("div", { class: "item-desc-preview muted small", hidden: true });
        const panel = h("div", { class: "item-desc", hidden: true });
        const descBtn = h("button", { class: "item-desc-btn", type: "button", text: "📝", "aria-expanded": "false" });
        const editor = window.createDescriptionEditor({
          value: item.description, max: 5000, label: t("item.description"),
          onSave: async (value) => {
            try {
              const updated = await api.patch("/api/items/" + item.id, { description: value });
              item.description = updated.description;
              showDescription();
              return true;
            } catch (err) { reportError(err); return false; }
          },
        });
        editors.push(editor);
        panel.append(editor.el);
        function showDescription() {
          const lines = (item.description || "").split("\n");
          preview.textContent = lines[0] + (lines.length > 1 ? " …" : "");
          preview.hidden = !item.description || !panel.hidden;
          descBtn.classList.toggle("is-empty", !item.description);
          descBtn.title = t("item.description");
          descBtn.setAttribute("aria-label", t("item.description"));
        }
        function togglePanel() {
          panel.hidden = !panel.hidden;
          descBtn.setAttribute("aria-expanded", panel.hidden ? "false" : "true");
          showDescription();
          if (!panel.hidden && !item.description) editor.edit();
        }
        descBtn.addEventListener("click", togglePanel);
        preview.addEventListener("click", togglePanel);
        showDescription();

        // links: web addresses or local file/folder paths; a click asks the server to open them
        const linksBox = h("div", { class: "item-links", hidden: true });
        const linkForm = h("div", { class: "item-link-form", hidden: true });
        const linkBtn = h("button", { class: "item-link-btn", type: "button", text: "🔗", "aria-expanded": "false" });
        function renderLink(link) {
          const open = h("button", {
            class: "item-link", type: "button", title: link.target,
            onClick: async () => {
              try { await api.post("/api/item-links/" + link.id + "/open"); } catch (err) { reportError(err); }
            },
          }, h("span", { class: "item-link-icon", text: link.kind === "url" ? "🌐" : "📄", "aria-hidden": "true" }), h("span", { class: "item-link-name", text: link.title }));
          open.setAttribute("aria-label", t("item.link_open", { title: link.title }));
          const del = h("button", {
            class: "item-link-del", type: "button", text: "✕", title: t("item.link_delete"), "aria-label": t("item.link_delete"),
            onClick: async () => {
              try {
                await api.del("/api/item-links/" + link.id);
                item.links.splice(item.links.indexOf(link), 1);
                chip.remove();
                showLinks();
              } catch (err) { reportError(err); }
            },
          });
          const chip = h("span", { class: "item-link-chip" }, open, del);
          return chip;
        }
        function showLinks() {
          linksBox.hidden = item.links.length === 0;
          linkBtn.classList.toggle("is-empty", item.links.length === 0);
          const label = t("item.links");
          linkBtn.title = label;
          linkBtn.setAttribute("aria-label", label);
        }
        item.links = item.links || [];
        item.links.forEach((l) => linksBox.append(renderLink(l)));
        const linkInput = h("input", {
          class: "item-link-input", type: "text", maxlength: "2000",
          placeholder: t("item.link_placeholder"), "aria-label": t("item.links"),
        });
        async function addLink() {
          const value = linkInput.value.trim();
          if (!value) return;
          try {
            const link = await api.post("/api/items/" + item.id + "/links", { target: value });
            item.links.push(link);
            linksBox.append(renderLink(link));
            linkInput.value = "";
            showLinks();
            linkInput.focus(); // several links in a row
          } catch (err) { reportError(err); }
        }
        function closeLinkForm() {
          linkForm.hidden = true;
          linkInput.value = "";
          linkBtn.setAttribute("aria-expanded", "false");
          linkBtn.focus();
        }
        linkInput.addEventListener("keydown", (e) => {
          if (e.key === "Enter") { e.preventDefault(); addLink(); }
          else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); closeLinkForm(); }
        });
        linkForm.append(
          linkInput,
          h("button", { class: "btn small", type: "button", text: t("item.link_add"), onClick: addLink }),
          h("button", { class: "btn small", type: "button", text: t("common.cancel"), onClick: closeLinkForm }));
        linkBtn.addEventListener("click", () => {
          if (!linkForm.hidden) { closeLinkForm(); return; }
          linkForm.hidden = false;
          linkBtn.setAttribute("aria-expanded", "true");
          linkInput.focus();
        });
        showLinks();

        async function duplicate() {
          try {
            const copy = await api.post("/api/items/" + item.id + "/duplicate");
            own.k.items.splice(own.k.items.indexOf(item) + 1, 0, copy);
            row.after(own.renderItem(copy));
            own.updateProgress();
            sync();
          } catch (err) { reportError(err); }
        }
        // "Pindah ke …": to the end of another checklist of this card
        async function moveToEnd(target) {
          try {
            await api.post("/api/items/" + item.id + "/move", { checklist_id: target.k.id });
            target.items.append(row);
            adopt(target);
          } catch (err) { reportError(err); }
        }
        // Called after the server accepted a move (menu or drag): the row is already in the target DOM.
        function adopt(target) {
          const from = own;
          from.k.items.splice(from.k.items.indexOf(item), 1);
          own = target;
          item.checklist_id = target.k.id;
          // the DOM order is the truth: rebuild the target's array from it
          const order = [...target.items.children].map((r) => r._item).filter(Boolean);
          target.k.items.splice(0, target.k.items.length, ...order);
          from.updateProgress();
          if (target !== from) target.updateProgress();
          sync();
        }
        const menuBtn = h("button", {
          class: "icon-btn item-menu-btn", type: "button", text: "⋯", title: t("item.menu"), "aria-label": t("item.menu"),
          "aria-haspopup": "menu", "aria-expanded": "false",
        });
        menuBtn.addEventListener("click", (e) => {
          e.stopPropagation();
          const entries = [{ label: t("menu.duplicate"), onSelect: duplicate }];
          for (const target of ctls.values()) {
            if (target === own) continue;
            const name = Array.from(target.k.title);
            const short = name.length > 30 ? name.slice(0, 30).join("") + "…" : target.k.title;
            entries.push({ label: t("item.move_to", { title: short }), onSelect: () => moveToEnd(target) });
          }
          window.openPopupMenu(menuBtn, entries, t("item.menu"));
        });

        const handle = h("span", { class: "item-handle", text: "⋮⋮", title: t("item.drag"), "aria-hidden": "true" });
        const row = h("div", { class: "check-item" + (item.done ? " is-done" : "") },
          handle, check, h("div", { class: "item-body" }, text, linksBox, linkForm, preview, panel, datesBox), linkBtn, descBtn, summary, menuBtn, remove);
        row._item = item;
        // the drag & drop code reports a finished move here
        row.addEventListener("itemmoved", (e) => {
          const target = ctls.get(e.detail.checklistId);
          if (target) adopt(target);
        });
        window.dnd.makeItemDraggable(row, handle);
        return row;
      }
      const ctl = { k, items, updateProgress, renderItem: (i) => renderItem(i, ctl) };
      ctls.set(k.id, ctl);
      k.items.forEach((i) => items.append(ctl.renderItem(i)));

      const titleEl = h("h4", { class: "checklist-title", text: k.title, tabindex: "0", role: "button", title: t("common.click_to_rename") });
      function startTitleEdit() {
        editInline(titleEl, {
          value: k.title, max: 200,
          onSave: async (value) => {
            try {
              const updated = await api.patch("/api/checklists/" + k.id, { title: value });
              k.title = updated.title;
            } catch (err) { reportError(err); }
            titleEl.textContent = k.title;
          },
        });
      }
      titleEl.addEventListener("click", startTitleEdit);
      titleEl.addEventListener("keydown", (e) => { if (e.key === "Enter") startTitleEdit(); });

      const remove = h("button", {
        class: "icon-btn", type: "button", text: "✕", title: t("checklist.delete"), "aria-label": t("checklist.delete"),
        onClick: async () => {
          if (!(await confirmDialog(t("checklist.delete_confirm", { title: k.title })))) return;
          try {
            await api.del("/api/checklists/" + k.id);
            checklists.splice(checklists.indexOf(k), 1);
            ctls.delete(k.id);
            el.remove();
            sync();
          } catch (err) { reportError(err); }
        },
      });

      const copyBtn = h("button", {
        class: "icon-btn", type: "button", text: "⧉", title: t("checklist.duplicate"), "aria-label": t("checklist.duplicate"),
        onClick: async () => {
          // the suffix is part of the 200-character limit, so shorten the old name, not the suffix
          const chars = (str) => Array.from(str);
          let title = t("checklist.copy_title", { title: k.title });
          const over = chars(title).length - 200;
          if (over > 0) title = t("checklist.copy_title", { title: chars(k.title).slice(0, chars(k.title).length - over).join("") });
          try {
            const copy = await api.post("/api/checklists/" + k.id + "/duplicate", { title });
            copy.items = copy.items || [];
            checklists.splice(checklists.indexOf(k) + 1, 0, copy);
            el.after(renderChecklist(copy));
            sync();
          } catch (err) { reportError(err); }
        },
      });

      const addItem = addForm({
        triggerLabel: t("item.add"), placeholder: t("item.placeholder"), submitLabel: t("item.create"),
        max: 500, multiline: true,
        onSubmit: async (value) => {
          const item = await api.post("/api/checklists/" + k.id + "/items", { text: value });
          k.items.push(item);
          items.append(ctl.renderItem(item));
          updateProgress();
          sync();
        },
      });

      const el = h("div", { class: "checklist", "data-id": k.id },
        h("div", { class: "checklist-head" }, titleEl, progressText, copyBtn, remove),
        h("div", { class: "progress" }, bar),
        items,
        addItem);
      updateProgress();
      window.dnd.attachChecklistDropZone(el);
      return el;
    }
    checklists.forEach((k) => checklistsBox.append(renderChecklist(k)));

    const addChecklist = addForm({
      triggerLabel: t("checklist.add"), placeholder: t("checklist.name_placeholder"), submitLabel: t("checklist.create"),
      max: 200,
      onSubmit: async (value) => {
        const k = await api.post("/api/cards/" + card.id + "/checklists", { title: value });
        k.items = k.items || [];
        checklists.push(k);
        checklistsBox.append(renderChecklist(k));
        sync();
      },
    });

    // ---------- footer ----------
    const deleteBtn = h("button", {
      class: "btn danger-outline", type: "button", text: t("cards.delete"),
      onClick: async () => {
        if (!(await confirmDialog(t("cards.delete_confirm", { title: card.title })))) return;
        try {
          await api.del("/api/cards/" + card.id);
          ctx.removeCard(card.id);
          dialog.close();
        } catch (err) { reportError(err); }
      },
    });

    const moveBtn = h("button", {
      class: "btn", type: "button", text: t("menu.move"),
      onClick: () => window.openMoveDialog(card, ctx, (res) => {
        dialog.close();
        if (res.board_changed) ctx.removeCard(card.id);
        else window.reloadView();
      }),
    });

    // ---------- activity log (last section, hidden until asked for) ----------
    const cardLog = window.createActivityLog({ url: "/api/cards/" + card.id + "/activity", showContext: false });
    const logCaret = h("span", { "aria-hidden": "true", text: "▸" });
    const logBox = h("div", { class: "log-box", hidden: true }, cardLog.el);
    const logToggle = h("button", {
      class: "section-toggle", type: "button", "aria-expanded": "false",
      onClick: () => {
        const open = logBox.hidden; // about to open
        logBox.hidden = !open;
        logToggle.setAttribute("aria-expanded", open ? "true" : "false");
        logCaret.textContent = open ? "▾" : "▸";
        if (open) cardLog.reload(); // always fresh: things changed since it was last shown
      },
    }, t("modal.log"), " ", logCaret);
    const logSection = h("section", { class: "modal-section modal-log" },
      h("h3", { class: "modal-section-title" }, logToggle), logBox);

    const body = h("div", { class: "modal-body" },
      header,
      h("section", { class: "modal-section" },
        h("div", { class: "label-head" }, h("h3", { class: "modal-section-title" }, labelsToggle), labelsSummary),
        labelsBox),
      section("modal.schedule", dueRow),
      section("modal.description", descriptionEditor.el),
      section("modal.attachments", attachmentsBox),
      section("modal.checklists", checklistsBox, addChecklist),
      logSection,
      h("footer", { class: "modal-footer" }, moveBtn, deleteBtn));

    const dialog = h("dialog", { class: "dialog card-modal", "aria-label": card.title }, body);
    dialog.addEventListener("close", () => dialog.remove());
    // Closing with unsaved text asks first; the text is never dropped silently.
    async function requestClose() {
      if (editors.some((ed) => ed.el.isConnected && ed.isDirty()) &&
          !(await confirmDialog(t("modal.discard_confirm"), t("common.discard"), t("common.back")))) return;
      dialog.close();
    }
    dialog.addEventListener("cancel", (e) => { e.preventDefault(); requestClose(); }); // Esc
    // a click on the dialog element itself (not its content) is a click on the backdrop
    dialog.addEventListener("click", (e) => { if (e.target === dialog) requestClose(); });
    document.body.append(dialog);
    dialog.showModal();
  }

  window.openCardModal = openCardModal;
})();
