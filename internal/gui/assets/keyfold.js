export function toggleKeyFold(provider, control, open) {
  const list = control.closest(".accts.keys");
  if (!list?.isConnected) return;
  if (open) keysOpen[provider.id] = { q: "" };
  else delete keysOpen[provider.id];
  const editor = list.closest(".ebody");
  const scroll = editor?.scrollTop ?? 0;
  modalMark(list);
  const fresh = renderKeyAccounts(provider);
  list.className = fresh.className;
  list.replaceChildren(...fresh.childNodes);
  list.querySelector(open ? ".keys-filter" : ".keys-more")?.focus(NO_SCROLL);
  if (editor) editor.scrollTop = scroll;
}
