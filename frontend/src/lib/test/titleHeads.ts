/** Every h1 with the eyebrow of the page head it stands in. */
export const titleHeads = (container: Element) =>
  [...container.querySelectorAll('h1')].map((h1) => ({
    eyebrow: h1.closest('header.page-head')?.querySelector('.eyebrow')?.textContent,
    title: h1.textContent
  }));
