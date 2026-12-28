import { notifyManager, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
// The DOM build of the provider: it can apply an update outside a transition (flushSync).
import { RouterProvider } from 'react-router/dom'
import { shouldRetryQuery } from '@/shared/api/client'
import { FocusRing } from '@/shared/ui/FocusRing'
import { Tooltip } from '@/shared/ui/Tooltip'
import { PadCommands } from '@/shared/pad/PadCommands'
import { PadKeyboard } from '@/shared/pad/PadKeyboard'
import './styles/index.css'
import { startPadNavigation } from '@/shared/pad/navigation'
import { afterPageMotion, startPageMotion } from '@/shared/lib/pageMotion'
import { firstPage, firstPath, preloadLikelyPages } from './lazyPages'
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
// An answer of the hub draws the page again: one that comes while a page is moving in waits for it to land.
notifyManager.setScheduler((tell) => afterPageMotion(() => setTimeout(tell, 0)))
startTvApp()
preloadLikelyPages()
prefetchFirst(queryClient, firstPath(window.location.pathname))

void firstPage().then(() =>
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
        <PadCommands />
        <PadKeyboard />
        <FocusRing />
        <Tooltip />
      </QueryClientProvider>
    </StrictMode>,
  ),
)
