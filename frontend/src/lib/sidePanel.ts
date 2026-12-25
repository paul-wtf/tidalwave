import type { Attachment } from 'svelte/attachments';
import type { Writable } from 'svelte/store';

/** Focus and dismissal for a panel that is opened by a button somewhere else. */
export function sidePanel(open: Writable<boolean>, name: string): Attachment<HTMLElement> {
  return (panel) => {
    const opener = document.activeElement as HTMLElement | null;
    panel.focus();

    function onClick(e: MouseEvent) {
      // composedPath, because a button that swaps itself out is already detached by now.
      const path = e.composedPath();
      // In a browser the click that opens the panel is still on its way to window when the panel mounts.
      const onOpener = path.some((t) => t instanceof HTMLElement && t.dataset.opens === name);
      if (path.includes(panel) || onOpener) return;
      const taken = document.activeElement !== document.body && !panel.contains(document.activeElement);
      open.set(false);
      if (!taken) opener?.focus();
    }
    function onKey(e: KeyboardEvent) {
      if (e.key !== 'Escape') return;
      open.set(false);
      opener?.focus();
    }

    window.addEventListener('click', onClick);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('click', onClick);
      window.removeEventListener('keydown', onKey);
    };
  };
}
