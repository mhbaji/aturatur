// Long-text field with an explicit Edit / Save / Cancel flow (used for the card
// description and, later, for checklist item descriptions).
//
//   const ed = createDescriptionEditor({ value, max, label, onSave });
//   ed.el          the element to put in the page
//   ed.isDirty()   true while the editor is open with unsaved changes
//   ed.edit()      switch to edit mode (e.g. when the field is empty and was just opened)
//
// onSave(newValue) must resolve to true when the text was stored; on false the
// editor stays open so nothing typed is lost.
(function () {
  const { t } = window.i18n;
  const { h } = window.dom;

  function createDescriptionEditor({ value, max, label, onSave }) {
    let saved = value || "";
    let editing = false;
    let area = null;

    const root = h("div", { class: "desc-editor" });

    function renderView() {
      editing = false;
      area = null;
      const view = saved
        ? h("div", { class: "desc-view", text: saved })
        : h("div", { class: "desc-view desc-empty", text: t("modal.description_none") });
      const edit = h("button", { class: "btn", type: "button", text: t("modal.description_edit"), "aria-label": label + ": " + t("modal.description_edit") });
      const open = () => renderEdit();
      view.addEventListener("click", open);
      edit.addEventListener("click", open);
      root.replaceChildren(view, h("div", { class: "row" }, edit));
      return edit;
    }

    function renderEdit() {
      editing = true;
      area = h("textarea", {
        class: "inline-edit description", rows: 5, maxlength: max,
        placeholder: t("modal.description_placeholder"), "aria-label": label,
      });
      area.value = saved;
      const save = h("button", { class: "btn primary", type: "button", text: t("common.save"), title: "Ctrl+Enter" });
      const cancel = h("button", { class: "btn ghost", type: "button", text: t("common.cancel") });

      async function doSave() {
        const next = area.value;
        if (next === saved) { renderView().focus(); return; }
        save.disabled = cancel.disabled = true;
        let ok = false;
        try { ok = await onSave(next); } catch (_) { ok = false; }
        if (ok) { saved = next; renderView().focus(); }
        else { save.disabled = cancel.disabled = false; area.focus(); }
      }
      function doCancel() { renderView().focus(); }

      save.addEventListener("click", doSave);
      cancel.addEventListener("click", doCancel);
      area.addEventListener("keydown", (e) => {
        if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); doCancel(); }
        else if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); doSave(); }
      });
      root.replaceChildren(area, h("div", { class: "row" }, save, cancel));
      area.focus();
      area.setSelectionRange(area.value.length, area.value.length);
    }

    renderView();
    return { el: root, isDirty: () => editing && area !== null && area.value !== saved, edit: () => { if (!editing) renderEdit(); } };
  }

  window.createDescriptionEditor = createDescriptionEditor;
})();
