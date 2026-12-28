// A wait in the middle of the space it is given, as StateScreen centres an outcome: the page's
// whole area where it has one (h-full), at least 40% of the screen where it has none.
export function Spinner({ label }: { label: string }) {
  return (
    <div role="status" className="flex h-full min-h-[40vh] flex-col items-center justify-center gap-4 text-muted">
      <span className="size-7 animate-spin rounded-full border-2 border-line border-t-ember motion-reduce:animate-none" />
      <span className="text-[14px]">{label}</span>
    </div>
  )
}
