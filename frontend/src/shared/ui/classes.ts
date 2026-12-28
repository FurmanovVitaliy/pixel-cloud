// Class lists shared by controls that are not one component: a file link looks like a button,
// a year is a chip without being a filter toggle.

// Every button: the press gives under the finger (press, app/styles/utilities.css), colours settle on hover.
// All of them have one height and one corner (--btn, app/styles/tokens.css).
// A button has a fixed height, so its label never breaks: a second line would spill out of it.
// Where a row is too narrow, the row wraps the buttons, not their words.
export const buttonBase =
  'press tap-44 relative inline-flex h-(--btn) items-center justify-center gap-2 whitespace-nowrap rounded-(--btn-corner) text-[14px] font-semibold tracking-[-0.01em] [corner-shape:superellipse(1.5)] transition-[background-color,color,transform,opacity,box-shadow] duration-(--dur-2) ease-out-expo disabled:pointer-events-none disabled:opacity-45'

// A picked chip takes the ember edge. Shared by the filter chips (categories, rating, years).
export function chipClass(on: boolean) {
  return `press tap-44 inline-flex h-(--btn) items-center gap-1.5 rounded-(--btn-corner) border px-3 text-left text-[13px] [corner-shape:superellipse(1.5)] font-semibold transition-colors disabled:opacity-40 ${
    on ? 'border-ember bg-ember/10 text-ink' : 'border-line hover:bg-raised'
  }`
}

// An outlined row action that is a file to save: an anchor, since a router link would open the
// download path as a page. It looks like a quiet outline button.
export const fileLinkClass = `${buttonBase} shrink-0 border border-line bg-ground px-4 text-ink hover:bg-surface active:bg-surface`

// Links inside a sentence or under a form: underlined, the line lights up on hover. A phone gets a
// finger-sized target around the words (hit-area) without the line growing.
export const textLinkClass =
  'hit-area font-semibold text-ink underline decoration-ink/40 underline-offset-4 transition-colors duration-(--dur-2) ease-out-expo hover:decoration-ink active:decoration-ink'
