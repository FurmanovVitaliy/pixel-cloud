// What lies over the page and takes its keys: a window, or an open list of choices too.
export const modalOpen = () => document.querySelector('[aria-modal="true"]') !== null
export const overlayOpen = () => modalOpen() || document.querySelector('[role="listbox"]') !== null
