import { useMutation, useQuery } from '@tanstack/react-query'
import { Monitor } from 'lucide-react'
import { stationBinaryUrl, stationsApi, tvApkMetaUrl, tvApkUrl } from '@/shared/api/stations'
import { when } from '@/shared/lib/when'
import { Alert, Button, CopyButton, fileLinkClass } from '@/shared/ui'

// A download for a computer: on a touch screen the button gives way to where to find it.
function OnComputer() {
  return (
    <span className="ml-auto hidden h-9 shrink-0 items-center gap-2 text-[13px] font-medium text-faint touch:flex">
      <Monitor className="size-4" aria-hidden /> On a computer
    </span>
  )
}

type TvApkMeta = { versionName?: string }

// StationDownload gives the player the station and a one-time code to install it with. The
// station waits until the owner accepts it.
export function StationDownload() {
  const create = useMutation({ mutationFn: stationsApi.createInstallCode })
  const command =
    create.data && `chmod +x pixel-cloud-station && sudo ./pixel-cloud-station install -code ${create.data.code}`

  return (
    <section className="@container flex min-w-0 shrink-0 flex-col border-t border-line pt-8 max-lg:order-6 ultra:border-t-0 ultra:pt-0">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 flex-1 @max-[21rem]:w-full @max-[21rem]:flex-none">
          <h2 className="text-h2 font-bold tracking-[-0.01em]">Share your PC</h2>
          <p className="mt-1 text-[14px] text-muted">
            Run a station on a Linux PC with Docker and a GPU. It starts serving once the owner accepts it.
          </p>
        </div>
        <Button
          variant="outline"
          className="ml-auto tap-44 h-9! shrink-0 touch:hidden"
          disabled={create.isPending}
          onClick={() => create.mutate()}
        >
          {create.isPending ? 'Preparing…' : 'Get the station'}
        </Button>
        <OnComputer />
      </div>

      <div className="mt-4 shrink-0 space-y-4 empty:hidden">
        {create.isError && <Alert kind="error">The install code was not made. Try again.</Alert>}
        {create.data && (
          <Alert kind="success">
            <ol className="list-decimal space-y-2 pl-5">
              <li>
                <a className="font-semibold underline decoration-2" href={stationBinaryUrl} download>
                  Download the station
                </a>
              </li>
              <li>
                In the folder you saved it to, run:
                <span className="mt-1 flex items-start gap-1 rounded-[8px] bg-ground/60 py-1 pr-1 pl-3">
                  <code className="min-w-0 flex-1 py-1 font-semibold break-words select-all">{command}</code>
                  <CopyButton text={command!} label="Copy the command" />
                </span>
              </li>
              <li>Answer its questions, then wait: the owner sees who installed it and lets it in.</li>
            </ol>
            <p className="mt-2 text-[13px]">
              The code works once, until {when(create.data.expiresAt)}. It is not shown again.
            </p>
          </Alert>
        )}
      </div>
    </section>
  )
}

// TvApp is the Android TV build publish.sh puts on the site. The version comes
// from the same JSON the television reads.
export function TvApp() {
  const meta = useQuery({
    queryKey: ['tv-apk'],
    retry: false,
    queryFn: async (): Promise<TvApkMeta | null> => {
      try {
        const res = await fetch(tvApkMetaUrl)
        if (!res.ok) return null
        const body = (await res.json()) as TvApkMeta
        const versionName = typeof body.versionName === 'string' ? body.versionName : undefined
        if (!versionName) return null
        return { versionName }
      } catch {
        return null
      }
    },
  })
  const version = meta.data?.versionName

  return (
    <section className="@container flex min-w-0 shrink-0 flex-col max-lg:order-7">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 flex-1 @max-[21rem]:w-full @max-[21rem]:flex-none">
          <h2 className="text-h2 font-bold tracking-[-0.01em]">Android TV</h2>
          <p className="mt-1 text-[14px] text-muted">
            The PixelCloud client app for a television. Better user experience on your TV.
            {version ? ` Version ${version}.` : ''}
          </p>
        </div>
        <a className={`${fileLinkClass} ml-auto touch:hidden`} href={tvApkUrl} download>
          Download the app
        </a>
        <OnComputer />
      </div>
    </section>
  )
}
