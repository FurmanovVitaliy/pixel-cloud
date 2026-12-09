export function Spinner({ label }: { label: string }) {
  return (
    <div role="status" className="flex min-h-[40vh] flex-col items-center justify-center gap-4 text-muted">
      <span className="size-7 animate-spin rounded-full border-2 border-line border-t-ember motion-reduce:animate-none" />
      <span className="text-[14px]">{label}</span>
    </div>
  )
}
