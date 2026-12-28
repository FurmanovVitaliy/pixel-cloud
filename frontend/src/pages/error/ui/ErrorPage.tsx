import { StateScreen } from '@/shared/ui/StateScreen'

// What a page shows when it fails to draw: the screen stays the site's, with a way on, instead of
// the router's bare error text. A reload usually helps (a new release, a lost connection); the
// home page is the way out when it does not: a plain link, so the site starts anew.
export function ErrorPage() {
  return (
    <div className="app-canvas isolate h-dvh">
      <StateScreen
        page
        kind="error"
        title="Something went wrong"
        text="This page could not be shown. Reload it, or go back to the home page."
        action={
          <>
            <button type="button" className="state-go" onClick={() => window.location.reload()}>
              Reload
            </button>
            <a href="/" className="state-other">
              Home page
            </a>
          </>
        }
      />
    </div>
  )
}
