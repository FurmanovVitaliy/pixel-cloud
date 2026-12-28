import { Link } from 'react-router'
import { useMe } from '@/entities/viewer'
import { StateScreen } from '@/shared/ui/StateScreen'

// The way back depends on who is lost: the library is only for logged-in players.
export function NotFoundPage() {
  const { user } = useMe()
  return (
    <StateScreen
      page
      kind="missing"
      title="This page does not exist"
      text="The link may be old, or it was typed with a mistake."
      action={
        <Link to={user ? '/library' : '/'} className="state-go">
          {user ? 'Open the library' : 'Go to the home page'}
        </Link>
      }
    />
  )
}
