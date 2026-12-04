const FORM_GRIDS = ".editor, .modal .editor.framed > .ebody, .editor .more .inner, .connect";
const TEXT_CONTROL = "input:not([type=checkbox], [type=radio], [type=hidden], [type=range], [type=color], [type=file]), textarea";
const ICON_ROWS = ".row, .tile.two";
const measure = document.createElement("canvas").getContext("2d");
const capitals = new Map();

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
  if (row.matches(".tile.two")) {
    const title = row.querySelector(".nm .n");
    alignIcon(row, title, title?.textContent.trim());
    return;
  }
  const icon = row.querySelector(":scope > :is(.ic, .pm-logo, .ag-handle)");
  const stacked = row.classList.contains("stat") || row.querySelector(":scope > .who.with-models, :scope > .who > .sub:not(:empty)");
  row.classList.toggle("icon-top", !!(icon && stacked));
  if (icon && stacked) alignIcon(row, row.querySelector(":scope > .who > .name"), row.classList.contains("stat") ? "H" : "");
}

function alignIcon(row, title, inkSample = "") {
  if (!title || !measure) return;
  const style = getComputedStyle(title);
  const font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
  if (!capitals.has(font)) {
    measure.font = font;
    capitals.set(font, measure.measureText("H"));
  }
  const metrics = capitals.get(font);
  const { fontBoundingBoxAscent: ascent, fontBoundingBoxDescent: descent, actualBoundingBoxAscent: capital } = metrics;
  if (!Number.isFinite(ascent + descent + capital)) return;
  const lineHeight = parseFloat(style.lineHeight) || ascent + descent;
  let top = (lineHeight + ascent - descent) / 2 - capital;
  if (inkSample) {
    const text = document.createRange();
    text.selectNodeContents(title);
    const line = text.getClientRects()[0];
    if (line?.height) {
      measure.font = font;
      const ink = inkSample === "H" ? capital : measure.measureText(inkSample).actualBoundingBoxAscent;
      if (ink > 0) top = line.top - title.getBoundingClientRect().top + ascent - ink;
    }
  }
  row.style.setProperty("--row-icon-top", `${Math.max(0, top)}px`);
}

for (const grid of document.querySelectorAll(FORM_GRIDS)) settleGrid(grid);
for (const row of document.querySelectorAll(ICON_ROWS)) settleIcon(row);
document.fonts?.addEventListener("loadingdone", () => {
  capitals.clear();
  for (const row of document.querySelectorAll(".row.icon-top, .tile.two")) settleIcon(row);
});

new MutationObserver((records) => {
  const grids = new Set(), rows = new Set();
  for (const record of records) {
    const grid = record.target.closest?.(FORM_GRIDS), row = record.target.closest?.(ICON_ROWS);
    if (grid) grids.add(grid);
    if (row) rows.add(row);
    for (const node of record.addedNodes) {
      if (node.nodeType !== Node.ELEMENT_NODE) continue;
      if (node.matches(FORM_GRIDS)) grids.add(node);
      for (const found of node.querySelectorAll(FORM_GRIDS)) grids.add(found);
      if (node.matches(ICON_ROWS)) rows.add(node);
      for (const found of node.querySelectorAll(ICON_ROWS)) rows.add(found);
    }
  }
  for (const grid of grids) settleGrid(grid);
  for (const row of rows) settleIcon(row);
}).observe(document.body, { childList: true, subtree: true });
