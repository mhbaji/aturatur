// Minimal i18n: t(key, params) looks up the Indonesian dictionary.
(function () {
  const dict = window.LANG_ID || {};

  function t(key, params) {
    let text = dict[key];
    if (text === undefined) return key; // visible fallback helps catch missing keys
    if (params) {
      for (const [name, value] of Object.entries(params)) {
        text = text.replaceAll("{" + name + "}", String(value));
      }
    }
    return text;
  }

  // Fill every element that has data-i18n="key".
  function apply(root) {
    (root || document).querySelectorAll("[data-i18n]").forEach((el) => {
      el.textContent = t(el.dataset.i18n);
    });
  }

  // Translate an API error code like "card_not_found" to a readable message.
  function errorText(code) {
    return dict["error." + code] || t("error.unknown");
  }

  const dateFmt = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium" });
  const formatDate = (value) => dateFmt.format(new Date(value));

  // "2026-12-31" (a calendar day without time zone) -> "31 Des 2026" in the user's locale.
  const dayFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short" });
  function formatDay(value) {
    const [y, m, d] = value.split("-").map(Number);
    return dayFmt.format(new Date(y, m - 1, d));
  }

  // 1536 -> "1,5 KB"
  const sizeFmt = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 });
  function formatSize(bytes) {
    if (bytes < 1024) return bytes + " B";
    if (bytes < 1024 * 1024) return sizeFmt.format(bytes / 1024) + " KB";
    return sizeFmt.format(bytes / (1024 * 1024)) + " MB";
  }

  window.i18n = { t, apply, errorText, formatDate, formatDay, formatSize };
  document.addEventListener("DOMContentLoaded", () => apply());
})();
