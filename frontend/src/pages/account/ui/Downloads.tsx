import { Link } from 'react-router'
import { useMutation, useQuery } from '@tanstack/react-query'
import { PixelArrow } from '@/shared/ui/PixelArrow'
import { stationBinaryUrl, stationsApi, tvApkMetaUrl, tvApkUrl } from '@/shared/api/stations'
import { when } from '@/shared/lib/when'
import { Alert, Button, CopyButton, fileLinkClass } from '@/shared/ui'

type TvApkMeta = { versionName?: string }

// StationDownload gives the player the station and a one-time code to install it with. The
// station waits until the owner accepts it.
export function StationDownload() {
  const create = useMutation({ mutationFn: stationsApi.createInstallCode })
  const command =
    create.data && `chmod +x pixel-cloud-station && sudo ./pixel-cloud-station install -code ${create.data.code}`

  return (
    <>
      <p>Install a station on a Linux PC with Docker and a GPU. The owner approves it before players can connect.</p>
      <Button className="mt-5 w-full touch:hidden" disabled={create.isPending} onClick={() => create.mutate()}>
        {create.isPending ? 'Preparing…' : 'Get the station'}
      </Button>
      <p className="mt-4 hidden touch:block">Open your account on the PC to download the station.</p>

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
    </>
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
    <>
      <p>Install PixelCloud on your TV, then scan its QR code or enter the code here.</p>
      <Link className="auth-submit my-5" to="/tv">
        Enter TV code <PixelArrow />
      </Link>
      <a className={`${fileLinkClass} w-full touch:hidden`} href={tvApkUrl} download>
        Download the app{version && ' · ' + version}
      </a>
      <p className="hidden touch:block">Download the TV app from your account on a computer.</p>
    </>
  )
}
