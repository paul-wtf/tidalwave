function typing(target: EventTarget | null): boolean {
  return (
    target instanceof HTMLElement &&
    (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName))
  );
}

/** `/` outside of a text field, or Ctrl+K and Cmd+K anywhere, unless something else took the key. */
export function isSearchKey(e: KeyboardEvent): boolean {
  if (e.defaultPrevented) return false;
  if (e.ctrlKey || e.metaKey) return e.key.toLowerCase() === 'k';
  return e.key === '/' && !e.altKey && !typing(e.target);
}
