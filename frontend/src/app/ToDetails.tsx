import { Navigate, useLocation } from 'react-router'

// The page is named Details in the navigation; its old address /info, the one the Steam policy
// links were given, keeps working with its section.
export function ToDetails() {
  const { hash } = useLocation()
  return <Navigate to={`/details${hash}`} replace />
}
