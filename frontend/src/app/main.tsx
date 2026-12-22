import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
// The DOM build of the provider: it can apply an update outside a transition (flushSync).
import { RouterProvider } from 'react-router/dom'
import { shouldRetryQuery } from '@/shared/api/client'
import { FocusRing } from '@/shared/ui/FocusRing'
import { Tooltip } from '@/shared/ui/Tooltip'
import { PadKeyboard } from '@/shared/pad/PadKeyboard'
import './styles/index.css'
import { startPadNavigation } from '@/shared/pad/navigation'
import { startPageMotion } from '@/shared/lib/pageMotion'
import { firstPage, preloadLikelyPages } from './lazyPages'
import { prefetchFirst } from './prefetchFirst'
import { router } from './router'
import { startTvApp } from '@/shared/lib/tvApp'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: shouldRetryQuery,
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
