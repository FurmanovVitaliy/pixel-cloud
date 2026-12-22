import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { authApi } from '@/shared/api/auth'
import { ApiError } from '@/shared/api/client'
import { Alert, Button, Field } from '@/shared/ui'

// AdminTools are the owner's tools under the password: invites and blocking a user.
export function AdminTools() {
  return (
    <div className="flex min-w-0 shrink-0 flex-col gap-8 border-t border-line pt-8 max-lg:order-8 [&>section+section]:border-t [&>section+section]:border-line [&>section+section]:pt-8">
      <Invites />
      <BlockUser />
    </div>
  )
}

// Invites are the only way to create an account. A new code is shown once. Who
// registered with an invite is not kept, so there is no list of them.
function Invites() {
  const create = useMutation({
    mutationFn: authApi.createInvite,
    onSuccess: (data) => {
      const link = `${location.origin}/register?invite=${encodeURIComponent(data.code)}`
      navigator.clipboard.writeText(link).catch(() => {})
    },
  })
  const revoke = useMutation({
    mutationFn: (id: string) => authApi.revokeInvite(id),
    onSuccess: () => create.reset(),
  })
  const link = create.data && `${location.origin}/register?invite=${encodeURIComponent(create.data.code)}`

  return (
    <section className="@container flex shrink-0 flex-col">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 flex-1 @max-[21rem]:w-full @max-[21rem]:flex-none">
          <h2 className="text-h2 font-bold tracking-[-0.01em]">Invite a friend</h2>
          <p className="mt-1 text-[14px] text-muted">Invite-only. Each code works once, for 7 days.</p>
        </div>
        <Button
          variant="outline"
          className="ml-auto tap-44 h-9! shrink-0"
          disabled={create.isPending}
          onClick={() => create.mutate()}
        >
          {create.isPending ? 'Creating…' : 'New invite'}
        </Button>
      </div>

      {/* The generated link is shown once and must stay visible, so it sits above the scrollable list. */}
      <div className="mt-4 shrink-0 space-y-4 empty:hidden">
        {create.isError && <Alert kind="error">The invite was not created.</Alert>}
        {create.data && (
          <Alert kind="success">
            Copied to clipboard. Send this link now: the code is not shown again.
            <span className="tabular mt-2 block font-semibold break-all select-all">{link}</span>
            <button
              type="button"
              className="mt-2 font-semibold underline decoration-2 disabled:opacity-60"
              disabled={revoke.isPending}
              onClick={() => create.data && revoke.mutate(create.data.id)}
            >
              {revoke.isPending ? 'Revoking…' : 'Revoke this invite'}
            </button>
          </Alert>
        )}
        {revoke.isSuccess && !create.data && (
          <Alert kind="success">The invite is revoked; the link no longer works.</Alert>
        )}
        {revoke.isError && <Alert kind="error">The invite was not revoked: it may already be used.</Alert>}
      </div>
    </section>
  )
}

function BlockUser() {
  const [email, setEmail] = useState('')
  const block = useMutation({
    mutationFn: () => authApi.blockUser(email.trim()),
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    block.mutate()
  }
  const notFound = block.error instanceof ApiError && block.error.status === 404

  return (
    <section className="shrink-0">
      <h2 className="text-h2 font-bold tracking-[-0.01em]">Block a user</h2>
      <p className="mt-1 text-[14px] text-muted">A blocked user can no longer log in or play.</p>
      <form onSubmit={submit} className="mt-6 flex flex-wrap items-end justify-end gap-3">
        <div className="min-w-[min(100%,240px)] flex-1">
          <Field
            compact
            label="Email"
            name="block-email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </div>
        {/* The field keeps a line for its note under it: the button sits level with the input. */}
        <Button
          type="submit"
          variant="outline"
          className="tap-44 h-9! mb-6 shrink-0"
          disabled={!email || block.isPending}
        >
          Block
        </Button>
      </form>
      <div className="mt-4">
        {block.isSuccess && <Alert kind="success">{email} is blocked.</Alert>}
        {block.isError && (
          <Alert kind="error">{notFound ? 'No user with this email.' : 'The user was not blocked.'}</Alert>
        )}
      </div>
    </section>
  )
}
