// Small DOM helpers shared by all views. Text is always set with textContent /
// text nodes, never innerHTML, so user input can never inject markup.
(function () {
  const { t, errorText } = window.i18n;

  // h("div", {class: "x", onClick: fn}, child, ...) -> HTMLElement
  function h(tag, props, ...children) {
    const el = document.createElement(tag);
    for (const [key, value] of Object.entries(props || {})) {
      if (value == null || value === false) continue;
      if (key === "class") el.className = value;
      else if (key === "text") el.textContent = value;
      else if (key.startsWith("on")) el.addEventListener(key.slice(2).toLowerCase(), value);
      else if (value === true) el.setAttribute(key, "");
      else el.setAttribute(key, value);
    }
    for (const child of children.flat()) {
      if (child == null || child === false) continue;
      el.append(child.nodeType ? child : document.createTextNode(String(child)));
    }
    return el;
  }

  // kind "info" gives a neutral toast; the default is the red error toast.
  function toast(message, kind) {
    const box = document.getElementById("toasts");
    const item = h("div", { class: "toast" + (kind === "info" ? " toast-info" : ""), text: message, role: "status" });
    box.append(item);
    setTimeout(() => item.remove(), 5000);
  }

  function reportError(err) {
    toast(errorText(err && err.code));
  }

  // Modal yes/no question. Resolves true when the user confirms.
  function confirmDialog(message, confirmLabel, cancelLabel) {
    return new Promise((resolve) => {
      const dialog = h("dialog", { class: "dialog" },
        h("form", { method: "dialog" },
          h("p", { text: message }),
          h("div", { class: "row end" },
            h("button", { class: "btn", value: "cancel", text: cancelLabel || t("common.cancel") }),
            h("button", { class: "btn danger", value: "ok", text: confirmLabel || t("common.delete") }))));
      dialog.addEventListener("close", () => {
        resolve(dialog.returnValue === "ok");
        dialog.remove();
      });
      document.body.append(dialog);
      dialog.showModal();
    });
  }

  // Replace `el` with a text field. Enter/blur saves, Escape cancels.
  // onSave(newValue) is only called when the value is non-empty and changed.
  function editInline(el, { value, max, multiline, onSave }) {
    const input = h(multiline ? "textarea" : "input", {
      class: "inline-edit",
      maxlength: max || 200,
      rows: multiline ? 2 : null,
      "aria-label": t("common.click_to_rename"),
    });
    input.value = value;
    let finished = false;
    function finish(save) {
      if (finished) return;
      finished = true;
      const next = input.value.trim();
      input.replaceWith(el);
      if (save && next && next !== value) onSave(next);
    }
    input.addEventListener("keydown", (e) => {
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); finish(false); } // keep an open dialog open
      else if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); finish(true); }
    });
    input.addEventListener("blur", () => finish(true));
    el.replaceWith(input);
    input.focus();
    input.select();
  }

  // A button that opens an inline "add" form. The form stays open after each
  // successful add so several items can be entered quickly. Escape closes it.
  function addForm({ triggerLabel, placeholder, submitLabel, max, multiline, onSubmit }) {
    const wrap = h("div", { class: "add-form" });
    const trigger = h("button", { class: "add-trigger", type: "button", text: triggerLabel, onClick: open });
    wrap.append(trigger);

    function close() {
      const form = wrap.querySelector("form");
      if (form) form.remove();
      trigger.hidden = false;
    }

    function open() {
      const input = h(multiline ? "textarea" : "input", {
        class: "inline-edit",
        placeholder,
        maxlength: max || 200,
        rows: multiline ? 2 : null,
        "aria-label": placeholder,
      });
      const submit = h("button", { class: "btn primary", type: "submit", text: submitLabel });
      const cancel = h("button", {
        class: "btn ghost", type: "button", text: "✕",
        title: t("common.cancel"), "aria-label": t("common.cancel"), onClick: close,
      });
      const form = h("form", { class: "add-form-open" }, input, h("div", { class: "row" }, submit, cancel));

      form.addEventListener("submit", async (e) => {
        e.preventDefault();
        const value = input.value.trim();
        if (!value) return;
        submit.disabled = true;
        try {
          await onSubmit(value);
          // Only clear if the user has not already started typing the next item.
          if (input.value.trim() === value) input.value = "";
        } catch (err) {
          reportError(err);
        } finally {
          submit.disabled = false;
          if (form.isConnected) input.focus();
        }
      });
      input.addEventListener("keydown", (e) => {
        if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); } // keep an open dialog open
        else if (e.key === "Enter" && multiline && !e.shiftKey) { e.preventDefault(); form.requestSubmit(); }
      });

      trigger.hidden = true;
      wrap.append(form);
      input.focus();
    }
    return wrap;
  }

  function showError(view, err, retry) {
    view.replaceChildren(
      h("div", { class: "empty" },
        h("p", { class: "error", text: errorText(err && err.code) }),
        h("button", { class: "btn", type: "button", text: t("common.retry"), onClick: retry })));
  }

  window.dom = { h, toast, reportError, confirmDialog, editInline, addForm, showError };
})();
