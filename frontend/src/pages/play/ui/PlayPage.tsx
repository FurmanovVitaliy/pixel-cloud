import { Navigate, useParams } from 'react-router'
import { usePlayerKeys } from '@/entities/keys'
import { useMe } from '@/entities/viewer'
import { PlayScreen } from './PlayScreen'

// PlayPage starts the game once the player's saved games are open in this tab: the
// station gets their keys from here, and without them there is nothing it could open or seal.
export function PlayPage() {
  const { gameId = '' } = useParams()
  const { user } = useMe()
  const keys = usePlayerKeys(user?.email ?? '')
  // Locked keys the player chose to play without: a clean profile.
  const without = keys.status === 'locked' && !!keys.withoutSaves
  const gate = keys.status === 'open' || without ? null : { status: keys.status, error: keys.error }
  return <PlayScreen key={gameId} gameId={gameId} gate={gate} saves={!without} />
}

// DemoPlayPage starts an anonymous, clean-profile showcase stream without login or saved-game keys.
export function DemoPlayPage() {
  const { gameId = '' } = useParams()
  const { user } = useMe()
  if (user) return <Navigate to="/library" replace />
  return <PlayScreen key={gameId} gameId={gameId} gate={null} saves={false} demo />
}
