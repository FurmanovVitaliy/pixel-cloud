import { RotateCw } from 'lucide-react'
import { StateScreen } from '../components/StateScreen'
import { Button, ButtonLink } from '../components/ui'

// What a page shows when it fails to draw: the screen stays the site's, with a way on, instead of
// the router's bare error text. A reload usually helps (a new release, a lost connection); the
// home page is the way out when it does not.
export function ErrorPage() {
  return (
    <div className="h-dvh bg-ground">
      <StateScreen
        kind="error"
        title="Something went wrong"
        text="This page could not be shown. Reload it, or go back to the home page."
        action={
          <div className="flex flex-wrap items-center justify-center gap-3">
            <Button onClick={() => window.location.reload()}>
              <RotateCw className="size-4" aria-hidden /> Reload
            </Button>
            <ButtonLink to="/" variant="ghost" reloadDocument>
              Home page
            </ButtonLink>
          </div>
        }
      />
    </div>
  )
}
