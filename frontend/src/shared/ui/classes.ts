// Class lists shared by controls that are not one component: a file link looks like a button,
// a year is a chip without being a filter toggle.

// Every button: the press gives under the finger (press, app/styles/utilities.css), colours settle on hover.
// A button has a fixed height, so its label never breaks: a second line would spill out of it.
// Where a row is too narrow, the row wraps the buttons, not their words.
export const buttonBase =
  'press relative inline-flex items-center justify-center gap-2 whitespace-nowrap font-semibold uppercase tracking-[0.04em] transition-[background-color,color,transform,opacity,box-shadow] duration-(--dur-2) ease-out-expo disabled:pointer-events-none disabled:opacity-45'

// A picked chip takes the ember edge. Shared by the filter chips (categories, rating, years).
export function chipClass(on: boolean) {
  return `press tap-44 inline-flex h-9 items-center gap-1.5 rounded-[8px] border px-3 text-left text-[13px] font-semibold transition-[border-color,background-color,color,transform] duration-(--dur-2) ease-out-expo disabled:pointer-events-none disabled:opacity-40 ${
    on
      ? 'border-ember bg-ember/10 text-ink'
      : 'border-line text-ink/85 hover:border-[#4a4a4a] hover:bg-raised active:bg-raised'
  }`
}

// An outlined row action that is a file to save: an anchor, since a router link would open the
// download path as a page. It looks like a quiet outline button.
export const fileLinkClass = `${buttonBase} tap-44 h-9 shrink-0 rounded-[8px] border border-line bg-ground px-5 text-[13px] text-ink hover:bg-surface active:bg-surface`

// A link out of the site (the Steam store, Steam's privacy settings) set as a button without a
// frame: it gives under the press and fades its light in like the buttons beside it.
export const outLinkClass = `${buttonBase} rounded-[8px] text-ink hover:bg-white/8 active:bg-white/8`

// Links inside a sentence or under a form: underlined, the line lights up on hover. A phone gets a
// finger-sized target around the words (hit-area) without the line growing.
export const textLinkClass =
  'hit-area font-semibold text-ink underline decoration-ink/40 underline-offset-4 transition-colors duration-(--dur-2) ease-out-expo hover:decoration-ink active:decoration-ink'
export const quietLinkClass =
  'hit-area text-muted underline decoration-muted/40 underline-offset-4 transition-colors duration-(--dur-2) ease-out-expo hover:text-ink hover:decoration-ink active:text-ink active:decoration-ink'
