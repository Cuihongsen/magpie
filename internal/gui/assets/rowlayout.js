const FORM_GRIDS = ".editor, .modal .editor.framed > .ebody, .editor .more .inner, .connect";
const TEXT_CONTROL = "input:not([type=checkbox], [type=radio], [type=hidden], [type=range], [type=color], [type=file]), textarea";

function textFirst(node) {
  for (let depth = 0; depth < 4 && node; depth++, node = node?.firstElementChild) {
    if (node.matches(".fbl:empty")) node = node.nextElementSibling;
    if (node?.matches(TEXT_CONTROL)) return true;
  }
  return false;
}

function settleGrid(grid) {
  for (const child of grid.children) {
    const label = child.tagName === "LABEL";
    const control = label ? child.nextElementSibling : child;
    child.classList.toggle("at-top", textFirst(control));
    if (label) child.classList.toggle("by-json", !!control?.matches(".extra-body") || !!control?.querySelector(":scope > .extra-body"));
  }
}

function settleIcon(row) {
  const icon = row.querySelector(":scope > :is(.ic, .pm-logo, .ag-handle)");
  const stacked = row.classList.contains("stat") || row.querySelector(":scope > .who.with-models, :scope > .who > .sub:not(:empty)");
  row.classList.toggle("icon-top", !!(icon && stacked));
}

for (const grid of document.querySelectorAll(FORM_GRIDS)) settleGrid(grid);
for (const row of document.querySelectorAll(".row")) settleIcon(row);

new MutationObserver((records) => {
  const grids = new Set(), rows = new Set();
  for (const record of records) {
    const grid = record.target.closest?.(FORM_GRIDS), row = record.target.closest?.(".row");
    if (grid) grids.add(grid);
    if (row) rows.add(row);
    for (const node of record.addedNodes) {
      if (node.nodeType !== Node.ELEMENT_NODE) continue;
      if (node.matches(FORM_GRIDS)) grids.add(node);
      for (const found of node.querySelectorAll(FORM_GRIDS)) grids.add(found);
      if (node.matches(".row")) rows.add(node);
      for (const found of node.querySelectorAll(".row")) rows.add(found);
    }
  }
  for (const grid of grids) settleGrid(grid);
  for (const row of rows) settleIcon(row);
}).observe(document.body, { childList: true, subtree: true });
