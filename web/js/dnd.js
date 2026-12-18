// Drag & drop for cards (between and inside lists), lists (inside a board) and
// checklist items (between and inside the checklists of one card),
// built on the native HTML5 drag events.
//
// While dragging, the element is moved live in the DOM so the user sees where it
// will land. On drop the new neighbours are read from the DOM and sent to the
// server (POST .../move). Esc or dropping outside restores the original place.
// If the server refuses, the screen is reloaded so it never shows a wrong order.
(function () {
  const { reportError } = window.dom;
  const api = window.api;

  // The item currently being dragged, or null.
  let drag = null;

  const idOf = (el) => Number(el.dataset.id);

  // First child (matching selector) whose middle is past the pointer, i.e. the
  // element the dragged item should be inserted before. null = go to the end.
  function insertionPoint(container, selector, pointer, axis) {
    const items = [...container.querySelectorAll(":scope > " + selector)].filter((e) => e !== drag.el);
    for (const item of items) {
      const r = item.getBoundingClientRect();
      const middle = axis === "y" ? r.top + r.height / 2 : r.left + r.width / 2;
      if (pointer < middle) return item;
    }
    return null;
  }

  function startDrag(type, el) {
    drag = {
      type,
      el,
      dropped: false,
      originParent: el.parentNode,
      originPrev: el.previousElementSibling,
      originNext: el.nextElementSibling,
      originList: type === "card" ? el.closest(".list") : null,
    };
    // Fade after the browser has taken the drag image, or the image fades too.
    setTimeout(() => el.classList.add("dragging"), 0);
  }

  function endDrag(el) {
    el.classList.remove("dragging");
    if (drag && !drag.dropped) {
      // cancelled (Esc) or dropped on a non-target: put it back
      drag.originParent.insertBefore(el, drag.originNext);
    }
    drag = null;
  }

  // ---------- cards ----------

  function makeCardDraggable(el) {
    el.draggable = true;
    el.addEventListener("dragstart", (e) => {
      if (e.target !== el) return; // e.g. text selection inside an editor
      e.stopPropagation(); // do not also start dragging the surrounding list
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", "card");
      startDrag("card", el);
    });
    el.addEventListener("dragend", () => endDrag(el));
  }

  async function dropCard() {
    const d = drag;
    d.dropped = true;
    const el = d.el;
    const listEl = el.closest(".list");
    const prev = el.previousElementSibling;
    const next = el.nextElementSibling;

    if (listEl === d.originList && prev === d.originPrev && next === d.originNext) return; // nothing changed

    const body = { list_id: idOf(listEl) };
    if (prev) body.after_id = idOf(prev);
    if (next) body.before_id = idOf(next);
    try {
      await api.post("/api/cards/" + idOf(el) + "/move", body);
      listEl.updateCount();
      if (d.originList && d.originList !== listEl && d.originList.isConnected) d.originList.updateCount();
    } catch (err) {
      reportError(err);
      window.reloadView();
    }
  }

  // Make a list accept dropped cards.
  function attachListDropZone(listEl) {
    const cards = listEl.querySelector(".cards");
    listEl.addEventListener("dragover", (e) => {
      if (!drag || drag.type !== "card") return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      const before = insertionPoint(cards, ".card", e.clientY, "y");
      if (before) {
        if (drag.el.nextElementSibling !== before) cards.insertBefore(drag.el, before);
      } else if (cards.lastElementChild !== drag.el) {
        cards.append(drag.el);
      }
    });
    listEl.addEventListener("drop", (e) => {
      if (!drag || drag.type !== "card") return;
      e.preventDefault();
      e.stopPropagation();
      dropCard();
    });
  }

  // ---------- lists ----------

  function makeListDraggable(listEl) {
    const header = listEl.querySelector(".list-header");
    // Only the header starts a list drag, so cards and text fields keep working.
    header.addEventListener("mousedown", (e) => {
      if (e.target.closest("button, input, textarea")) return;
      listEl.draggable = true;
    });
    listEl.addEventListener("dragstart", (e) => {
      if (e.target !== listEl) return;
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", "list");
      startDrag("list", listEl);
    });
    listEl.addEventListener("dragend", () => {
      listEl.draggable = false;
      endDrag(listEl);
    });
    attachListDropZone(listEl);
  }

  async function dropList() {
    const d = drag;
    d.dropped = true;
    const el = d.el;
    const prev = el.previousElementSibling;
    let next = el.nextElementSibling;
    if (next && !next.classList.contains("list")) next = null; // the "add list" button is not a list

    let originNext = d.originNext;
    if (originNext && !originNext.classList.contains("list")) originNext = null;
    if (prev === d.originPrev && next === originNext) return;

    const body = {};
    if (prev) body.after_id = idOf(prev);
    if (next) body.before_id = idOf(next);
    try {
      await api.post("/api/lists/" + idOf(el) + "/move", body);
    } catch (err) {
      reportError(err);
      window.reloadView();
    }
  }

  // Call once per board with the .lists container.
  function attachBoard(listsEl) {
    listsEl.addEventListener("dragover", (e) => {
      if (!drag || drag.type !== "list") return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      const addButton = listsEl.querySelector(":scope > .add-list");
      const target = insertionPoint(listsEl, ".list", e.clientX, "x") || addButton;
      if (drag.el.nextElementSibling !== target) listsEl.insertBefore(drag.el, target);
    });
    listsEl.addEventListener("drop", (e) => {
      if (!drag || drag.type !== "list") return;
      e.preventDefault();
      dropList();
    });
  }

  // ---------- checklist items ----------

  // Only the ⋮⋮ handle starts a drag, so selecting text and clicking inside a row keep working.
  function makeItemDraggable(row, handle) {
    handle.addEventListener("mousedown", () => { row.draggable = true; });
    row.addEventListener("dragstart", (e) => {
      if (e.target !== row) return;
      e.stopPropagation();
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", "item");
      startDrag("item", row);
    });
    row.addEventListener("dragend", () => {
      row.draggable = false;
      endDrag(row);
    });
  }

  // The whole checklist is the drop target (an empty one has no height of its own).
  function attachChecklistDropZone(checklistEl) {
    const items = checklistEl.querySelector(".check-items");
    checklistEl.addEventListener("dragover", (e) => {
      if (!drag || drag.type !== "item") return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      const before = insertionPoint(items, ".check-item", e.clientY, "y");
      if (before) {
        if (drag.el.nextElementSibling !== before) items.insertBefore(drag.el, before);
      } else if (items.lastElementChild !== drag.el) {
        items.append(drag.el);
      }
    });
    checklistEl.addEventListener("drop", (e) => {
      if (!drag || drag.type !== "item") return;
      e.preventDefault();
      e.stopPropagation();
      dropItem();
    });
  }

  async function dropItem() {
    const d = drag;
    d.dropped = true;
    const el = d.el;
    const prev = el.previousElementSibling;
    const next = el.nextElementSibling;
    if (el.parentNode === d.originParent && prev === d.originPrev && next === d.originNext) return; // nothing changed

    const checklistEl = el.closest(".checklist");
    const body = { checklist_id: idOf(checklistEl) };
    if (next) body.before_id = next._item.id;
    if (prev) body.after_id = prev._item.id;
    try {
      await api.post("/api/items/" + el._item.id + "/move", body);
      el.dispatchEvent(new CustomEvent("itemmoved", { detail: { checklistId: body.checklist_id } }));
    } catch (err) {
      reportError(err);
      // put the row back where it was; the modal's data was never touched
      d.originParent.insertBefore(el, d.originNext);
    }
  }

  window.dnd = { makeCardDraggable, makeListDraggable, attachBoard, makeItemDraggable, attachChecklistDropZone };
})();
