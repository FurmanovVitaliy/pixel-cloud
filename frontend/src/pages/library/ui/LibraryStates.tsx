import { StateScreen } from '@/shared/ui/StateScreen'

export function LibraryStates({
  reel,
  pending,
  error,
  empty,
  none,
  retry,
  showAll,
  clear,
}: {
  reel: boolean
  pending: boolean
  error: boolean
  empty: boolean
  none: boolean
  retry: () => void
  showAll: () => void
  clear: () => void
}) {
  if (pending && reel)
    return (
      <div role="status" aria-label="Loading the library" className="lib-reel">
        <div className="lib-stage">
          <div className="skeleton lib-art mx-auto h-full" />
        </div>
        <div className="skeleton mt-5 h-9 w-48 rounded-xl" />
      </div>
    )
  if (pending)
    return (
      <div role="status" className="lib-scroll">
        <span className="sr-only">Loading the library</span>
        <div aria-hidden className="lib-covers">
          {Array.from({ length: 24 }, (_, i) => (
            <div key={i} className="skeleton aspect-[3/4] rounded-2xl" />
          ))}
        </div>
      </div>
    )
  return (
    <div className="lib-scroll" data-pad-landing>
      {error ? (
        <StateScreen
          kind="error"
          title="Library unavailable"
          text={
            navigator.onLine
              ? 'It did not load: the server may be down.'
              : 'You are offline. It loads again when you reconnect.'
          }
          action={
            <button type="button" className="state-go" onClick={retry}>
              Try again
            </button>
          }
        />
      ) : empty ? (
        <StateScreen
          kind="empty"
          title="No games yet"
          text="Games appear here when a station comes online and scans its library."
        />
      ) : none ? (
        <StateScreen
          kind="empty"
          title="None of your games yet"
          text="The stations have none of the games your Steam account owns."
          action={
            <button type="button" className="state-go" onClick={showAll}>
              Show all games
            </button>
          }
        />
      ) : (
        <StateScreen
          kind="empty"
          title="No results found"
          text="Try another search or clear the filters."
          action={
            <button type="button" className="state-go" onClick={clear}>
              Clear filters
            </button>
          }
        />
      )}
    </div>
  )
}
