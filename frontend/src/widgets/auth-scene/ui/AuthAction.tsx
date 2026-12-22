import { Button } from '@/shared/ui'
import { PixelDots } from '@/shared/ui/PixelDots'

// AuthAction: the one action of a sign-in form, a light pill under it, tied to the form by its id
// (it stands outside the form, in AuthScene's actions). While the request runs the pill keeps its
// size and its words, the pixels after them saying it works.
//
// The pill and its words are named apart: between two of these screens the pill travels and stays
// whole while only the words roll from the old to the new (morph, authMotion.css).
export function AuthAction({
  form,
  busy,
  label,
  busyLabel,
}: {
  form: string
  busy: boolean
  label: string
  // The words while the request runs, without an ellipsis: the pixels follow them.
  busyLabel: string
}) {
  return (
    <Button
      form={form}
      type="submit"
      variant="pill"
      className="w-full"
      disabled={busy}
      aria-busy={busy}
      style={{ viewTransitionName: 'auth-pill' }}
    >
      <span className="inline-flex items-center gap-2" style={{ viewTransitionName: 'auth-pill-label' }}>
        {busy ? (
          <>
            {busyLabel} <PixelDots />
          </>
        ) : (
          label
        )}
      </span>
    </Button>
  )
}
