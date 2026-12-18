// "Lampiran" section of the card dialog: uploaded files and links.
// Files are checked here first for a quick message; the server checks again.
(function () {
  const { t, formatSize, formatDay } = window.i18n;
  const { h, toast, reportError, confirmDialog, addForm } = window.dom;
  const api = window.api;

  const MAX_BYTES = 20 * 1024 * 1024;
  const BLOCKED = new Set(["exe", "bat", "cmd", "ps1", "msi", "scr", "js", "vbs"]);

  // Same rule as the server: any extension after the first character, any case, double extensions too.
  function isBlocked(name) {
    const base = name.replace(/\\/g, "/").split("/").pop().trim().replace(/[. ]+$/, "").replace(/:/g, ".");
    return base.toLowerCase().split(".").slice(1).some((p) => BLOCKED.has(p.trim()));
  }

  // items: the card's attachments (mutated); onChange() runs after every add/remove.
  function createAttachmentsSection(card, items, onChange) {
    const list = h("ul", { class: "attach-list" });
    const status = h("div", { class: "muted small", role: "status" });

    function renderItem(a) {
      const isLink = a.kind === "link";
      let main;
      if (isLink) {
        main = h("button", {
          class: "attach-name link-btn", type: "button", text: a.title, title: a.url,
          onClick: async () => {
            try { await api.post("/api/attachments/" + a.id + "/open"); } catch (err) { reportError(err); }
          },
        });
      } else {
        main = h("a", {
          class: "attach-name", href: "/api/attachments/" + a.id + "/download", download: true, text: a.title,
          title: t("attach.download"),
        });
      }
      const meta = isLink
        ? new URL(a.url).host
        : formatSize(a.size) + " · " + formatDay(a.created_at.slice(0, 10));
      const remove = h("button", {
        class: "icon-btn", type: "button", text: "✕", title: t("attach.delete"), "aria-label": t("attach.delete"),
        onClick: async () => {
          if (!(await confirmDialog(t("attach.delete_confirm", { title: a.title })))) return;
          try {
            await api.del("/api/attachments/" + a.id);
            items.splice(items.indexOf(a), 1);
            row.remove();
            onChange();
          } catch (err) { reportError(err); }
        },
      });
      const row = h("li", { class: "attach-item", "data-id": a.id },
        h("span", { class: "attach-icon", "aria-hidden": "true", text: isLink ? "🔗" : "📎" }),
        h("div", { class: "attach-body" }, main, h("div", { class: "muted small", text: meta })),
        remove);
      return row;
    }
    items.forEach((a) => list.append(renderItem(a)));

    async function uploadFiles(files) {
      for (const file of files) {
        if (file.size > MAX_BYTES) { toast(window.i18n.errorText("attachment_too_large")); continue; }
        if (isBlocked(file.name)) { toast(window.i18n.errorText("attachment_type_blocked")); continue; }
        status.textContent = t("attach.uploading", { name: file.name });
        try {
          const form = new FormData();
          form.append("file", file, file.name);
          const a = await api.upload("/api/cards/" + card.id + "/attachments", form);
          items.push(a);
          list.append(renderItem(a));
          onChange();
        } catch (err) { reportError(err); }
      }
      status.textContent = "";
    }

    const picker = h("input", { type: "file", multiple: true, hidden: true, "aria-label": t("attach.upload") });
    picker.addEventListener("change", async () => {
      const files = [...picker.files];
      picker.value = "";
      await uploadFiles(files);
    });
    const uploadBtn = h("button", {
      class: "add-trigger", type: "button", text: t("attach.upload"), onClick: () => picker.click(),
    });

    const addLink = addForm({
      triggerLabel: t("attach.add_link"), placeholder: t("attach.link_placeholder"), submitLabel: t("attach.link_create"),
      max: 2000,
      onSubmit: async (value) => {
        const a = await api.post("/api/cards/" + card.id + "/links", { url: value });
        items.push(a);
        list.append(renderItem(a));
        onChange();
      },
    });

    const box = h("div", { class: "attachments" }, list, status,
      h("div", { class: "attach-actions" }, uploadBtn, picker), addLink);

    // drop files straight onto the section
    const hasFiles = (e) => [...(e.dataTransfer?.types || [])].includes("Files");
    box.addEventListener("dragover", (e) => { if (hasFiles(e)) { e.preventDefault(); box.classList.add("is-dropping"); } });
    box.addEventListener("dragleave", (e) => { if (!box.contains(e.relatedTarget)) box.classList.remove("is-dropping"); });
    box.addEventListener("drop", (e) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      box.classList.remove("is-dropping");
      uploadFiles([...e.dataTransfer.files]);
    });
    return box;
  }

  window.createAttachmentsSection = createAttachmentsSection;
})();
