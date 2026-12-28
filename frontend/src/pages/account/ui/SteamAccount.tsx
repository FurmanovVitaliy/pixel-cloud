import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link2 } from 'lucide-react'
import { useSearchParams } from 'react-router'
import { PrivacyLink, useSteamLink } from '@/features/steam-link'
import { authApi } from '@/shared/api/auth'
import { Alert, Button } from '@/shared/ui'
import { buttonBase } from '@/shared/ui/classes'
import { AccountPanel } from './AccountPanel'

function SteamMark() {
  return (
    <svg viewBox="0 0 48 48" className="size-9 shrink-0 fill-current max-sm:size-8" aria-hidden>
      <circle cx="24" cy="24" r="23" />
      <g className="fill-surface">
        <path d="M1 22l13 5 5 1 5-10 10 5-12 9-5 5L2 30z" />
        <circle cx="31.6" cy="16.8" r="9.4" />
        <circle cx="16.1" cy="32.4" r="7.2" />
      </g>
      <circle cx="31.6" cy="16.8" r="5.9" fill="none" stroke="currentColor" strokeWidth="2.8" />
      <path d="M12.4 28.5a5.4 5.4 0 1 1-1.6 5.3l3.6 1.5a3.7 3.7 0 1 0 2.8-6.8l-3.1-1.2z" />
    </svg>
  )
}

export function SteamAccount({ steamId }: { steamId?: string }) {
  const [params, setParams] = useSearchParams()
  return (
    <section data-pad-column className="account-steam" data-pad-landing={!steamId || undefined}>
      <h2>Steam account</h2>
      <div className="account-list flex items-center gap-3">
        <SteamMark />
        <div className="min-w-0 flex-1">
          <strong className="text-[15px]">{steamId ? 'Steam linked' : 'Not linked'}</strong>
          <p className="text-[13px] text-muted">
            {steamId ? 'Steam ID •••• ' + steamId.slice(-4) : 'Play games you own.'}
          </p>
        </div>
        <AccountPanel
          title="Steam"
          padKey="steam"
          padAction={steamId ? 'Manage' : 'Link Steam'}
          className={`${buttonBase} shrink-0 px-4 max-sm:px-3 ${steamId ? 'bg-raised hover:bg-line' : 'bg-ember font-[760]! text-ground hover:bg-spark'}`}
          trigger={steamId ? 'Manage' : 'Link Steam'}
          label={steamId ? 'Manage Steam account' : 'Link Steam'}
          initial={params.has('steam')}
          onDismiss={() => {
            if (params.has('steam'))
              setParams(
                (p) => {
                  p.delete('steam')
                  return p
                },
                { replace: true },
              )
          }}
        >
          <SteamDetails steamId={steamId} />
        </AccountPanel>
      </div>
    </section>
  )
}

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

// The player signs in on Steam's own page; the site never sees the Steam password.
function SteamDetails({ steamId }: { steamId?: string }) {
  const queryClient = useQueryClient()
  const [params] = useSearchParams()
  const link = useSteamLink()
  const unlink = useMutation({
    mutationFn: authApi.steamUnlink,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['me'] })
      queryClient.invalidateQueries({ queryKey: ['catalog'] })
    },
  })
  const outcome = steamOutcomes[params.get('steam') ?? '']
  return (
    <section className="flex w-full min-w-0 shrink-0 flex-col">
      <p className="mt-1 text-[14px] text-muted">
        Play the Steam games your account owns. Sign in on Steam’s site. Only play on stations you trust as they hold
        your Steam sign-in during play.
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
            <Button
              variant="quiet"
              data-pad-action="Unlink Steam"
              className="shrink-0"
              disabled={unlink.isPending}
              onClick={() => unlink.mutate()}
            >
              Unlink
            </Button>
          </>
        ) : (
          <Button
            className="w-full"
            data-pad-landing
            data-pad-action="Continue to Steam"
            disabled={link.isPending}
            onClick={() => link.mutate()}
          >
            <Link2 className="size-4" aria-hidden /> Continue to Steam
          </Button>
        )}
      </div>
      <div className="mt-4 space-y-3 empty:hidden">
        {outcome && <Alert kind={outcome.kind}>{outcome.text}</Alert>}
        {link.isError && <Alert kind="error">Linking is not available right now.</Alert>}
        {unlink.isError && <Alert kind="error">The Steam account was not unlinked. Try again.</Alert>}
      </div>
    </section>
  )
}
