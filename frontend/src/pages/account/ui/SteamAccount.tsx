import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link2 } from 'lucide-react'
import { useSearchParams } from 'react-router'
import { PrivacyLink, useSteamLink } from '@/features/steam-link'
import { authApi } from '@/shared/api/auth'
import { Alert, Button } from '@/shared/ui'

// What the gateway tells after Steam sent the browser back.
const steamOutcomes: Record<string, { kind: 'error' | 'success'; text: string }> = {
  linked: { kind: 'success', text: 'Your Steam account is linked.' },
  taken: {
    kind: 'error',
    text: 'This Steam account is linked to another player.',
  },
  refused: {
    kind: 'error',
    text: 'Steam did not confirm the account. Try again.',
  },
  expired: { kind: 'error', text: 'The link took too long. Start it again.' },
  login: {
    kind: 'error',
    text: 'Your login ended while you were on Steam. Log in and link again.',
  },
  error: {
    kind: 'error',
    text: 'The Steam account was not linked. Try again.',
  },
}

// SteamAccount links the player's Steam account: in the steam mode they play the games it owns.
// The player signs in on Steam's own page; the site never sees the Steam password.
export function SteamAccount({ steamId }: { steamId?: string }) {
  const queryClient = useQueryClient()
  const [params, setParams] = useSearchParams()
  const link = useSteamLink()
  const unlink = useMutation({
    mutationFn: authApi.steamUnlink,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['me'] })
      queryClient.invalidateQueries({ queryKey: ['catalog'] })
    },
  })
  const outcome = steamOutcomes[params.get('steam') ?? '']
  const dismiss = () =>
    setParams(
      (p) => {
        p.delete('steam')
        return p
      },
      { replace: true },
    )

  return (
    <section className="flex w-full min-w-0 shrink-0 flex-col max-lg:order-5">
      <h2 className="text-h2 font-bold tracking-[-0.01em]">Steam</h2>
      <p className="mt-1 text-[14px] text-muted">
        Play the Steam games your account owns. You sign in on Steam&apos;s page; we never see your password. During a
        session the station holds your Steam sign-in — only play on stations you trust.
      </p>
      <p className="mt-1">
        <PrivacyLink />
      </p>
      <div className="mt-6 flex items-center justify-between gap-3">
        {steamId ? (
          <>
            <a
              href={`https://steamcommunity.com/profiles/${steamId}`}
              target="_blank"
              rel="noreferrer"
              className="hit-area tabular min-w-0 text-[15px] font-semibold break-all transition-colors duration-(--dur-2) ease-out-expo hover:text-ember"
            >
              {steamId}
            </a>
            <Button variant="quiet" className="shrink-0" disabled={unlink.isPending} onClick={() => unlink.mutate()}>
              Unlink
            </Button>
          </>
        ) : (
          <Button
            variant="outline"
            className="ml-auto tap-44 h-9! shrink-0"
            disabled={link.isPending}
            onClick={() => link.mutate()}
          >
            <Link2 className="size-4" aria-hidden /> Link Steam
          </Button>
        )}
      </div>
      <div className="mt-4 space-y-3" onClick={dismiss}>
        {outcome && <Alert kind={outcome.kind}>{outcome.text}</Alert>}
        {link.isError && <Alert kind="error">Linking is not available right now.</Alert>}
        {unlink.isError && <Alert kind="error">The Steam account was not unlinked. Try again.</Alert>}
      </div>
    </section>
  )
}
