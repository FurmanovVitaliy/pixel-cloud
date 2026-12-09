import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { RouterProvider } from 'react-router'
import { isUnauthenticated } from './api/client'
import { FocusRing } from './components/FocusRing'
import { Tooltip } from './components/Tooltip'
import { PadKeyboard } from './components/PadKeyboard'
import './index.css'
import { startPadNavigation } from './nav/padNavigation'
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

startPadNavigation()
startTvApp()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
      <PadKeyboard />
      <FocusRing />
      <Tooltip />
    </QueryClientProvider>
  </StrictMode>,
)
