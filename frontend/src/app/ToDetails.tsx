import { Navigate, useLocation } from 'react-router'

// The page is named About in the navigation and lives at /details; its old address /info, the one the
// Steam policy links were given, keeps working with its section.
export function ToDetails() {
  const { hash } = useLocation()
  return <Navigate to={`/details${hash}`} replace />
}
