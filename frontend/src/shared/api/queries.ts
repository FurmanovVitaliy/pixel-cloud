import { authApi } from './auth'
import { demoApi } from './demo'
import { gamesApi } from './games'

// What several pages ask the hub for. One key and one request each, so all of them share the cached
// answer; how fresh it has to be is each page's own matter.
export const catalogQuery = { queryKey: ['catalog'], queryFn: () => gamesApi.list() }
export const demoCatalogQuery = { queryKey: ['demo-catalog'], queryFn: () => demoApi.list() }
export const currentPlayQuery = { queryKey: ['currentPlay'], queryFn: () => gamesApi.current() }
export const statsQuery = { queryKey: ['stats'], queryFn: () => gamesApi.stats() }
export const sessionsQuery = { queryKey: ['sessions'], queryFn: () => authApi.sessions() }
