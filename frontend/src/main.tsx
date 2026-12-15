import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
// The DOM build of the provider: it can apply an update outside a transition (flushSync).
import { RouterProvider } from 'react-router/dom'
import { isUnauthenticated } from './api/client'
import { FocusRing } from './components/FocusRing'
import { Tooltip } from './components/Tooltip'
import { PadKeyboard } from './components/PadKeyboard'
import './index.css'
import { startPadNavigation } from './nav/padNavigation'
import { startPageMotion } from './nav/pageMotion'
import { firstPage, preloadLikelyPages } from './nav/pages'
import { prefetchFirst } from './nav/prefetch'
import { router } from './router'
import { startTvApp } from './tvApp'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // A 401 has already been through a refresh; asking again does not help.
      retry: (count, err) => !isUnauthenticated(err) && count < 2,
      refetchOnWindowFocus: false,
    },
  },
})

// Safari on iPhone and iPad applies :active to a tapped control only while some touchstart listener
// is on the page; without one a button gives no sign under the finger.
document.addEventListener('touchstart', () => {}, { passive: true })

startPadNavigation()
startPageMotion(router)
startTvApp()
preloadLikelyPages()
prefetchFirst(queryClient, window.location.pathname)

void firstPage().then(() =>
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
        <PadKeyboard />
        <FocusRing />
        <Tooltip />
      </QueryClientProvider>
    </StrictMode>,
  ),
)
