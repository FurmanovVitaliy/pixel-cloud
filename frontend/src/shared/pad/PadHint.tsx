// A gamepad button's name beside what it does, shown only while the gamepad is in use. The line
// is trimmed to the capitals (on a block of its own: a flex box does not trim): Montserrat's line
// box sits its capitals a pixel above the middle of a 20 px frame.
export function PadHint({ label, className = '' }: { label: string; className?: string }) {
  return (
    <span
      aria-hidden
      className={`pad-hint h-5 min-w-7 shrink-0 items-center justify-center rounded-[5px] border border-line px-1 text-[10px] font-bold tracking-[0.04em] text-muted ${className}`}
    >
      <span className="block [text-box:trim-both_cap_alphabetic]">{label}</span>
    </span>
  )
}
