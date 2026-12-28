import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useLayoutEffect, useRef } from 'react'
import { useNavigate } from 'react-router'
import { keysActions } from '@/entities/keys'
import type { useLogout } from '@/features/auth'
import { authApi } from '@/shared/api/auth'
import { sessionsQuery } from '@/shared/api/queries'
import type { AuthSession } from '@/shared/api/types'
import { when } from '@/shared/lib/when'
import { usePad } from '@/shared/pad/bindings'
import { Alert, Button } from '@/shared/ui'

type Target = AuthSession | 'everywhere'

export function SessionConfirmation({
  target,
  logout,
  cancel,
  done,
}: {
  target: Target
  logout: ReturnType<typeof useLogout>
  cancel: () => void
  done: () => void
}) {
  const navigate = useNavigate()
  const client = useQueryClient()
  const safe = useRef<HTMLButtonElement>(null)
  usePad(safe, { b: cancel }, { hints: { b: 'Cancel' } })
  const opened = useRef(0)
  useLayoutEffect(() => {
    opened.current = performance.now()
    safe.current?.focus()
  }, [])
  const end = useMutation({
    mutationFn: async () => {
      if (target === 'everywhere') return authApi.revokeAllSessions()
      // Forget any local save key held for this session, as on logout.
      await keysActions.forget(target.sessionId)
      return authApi.revokeSession(target.sessionId)
    },
    onSuccess: () => {
      if (target === 'everywhere') {
        logout.mutate(undefined, { onSettled: () => navigate('/login') })
      } else {
        done()
        void client.invalidateQueries(sessionsQuery)
      }
    },
  })
  const busy = end.isPending || logout.isPending
  return (
    <div className="space-y-4">
      {target === 'everywhere' ? (
        <p>End every session, including this one?</p>
      ) : (
        <p>
          Sign out of PixelCloud on <strong>{target.device || 'Unknown device'}</strong>?
          <span className="mt-1 block text-[13px] text-muted">
            {target.country && target.country + ' · '}Last active {when(target.lastActivity)}
          </span>
        </p>
      )}
      {end.isError && <Alert kind="error">Could not sign out. Try again.</Alert>}
      <div className="flex flex-wrap justify-between gap-2">
        <Button data-pad-landing data-pad-action="Select" ref={safe} variant="outline" disabled={busy} onClick={cancel}>
          Cancel
        </Button>
        <Button
          variant="quiet"
          data-pad-action="Confirm"
          className="text-danger!"
          disabled={busy}
          onClick={() => {
            // The second press of a double click must not confirm the first.
            if (performance.now() - opened.current > 400) end.mutate()
          }}
        >
          {busy ? 'Signing out…' : target === 'everywhere' ? 'Log out everywhere' : 'End session'}
        </Button>
      </div>
    </div>
  )
}
