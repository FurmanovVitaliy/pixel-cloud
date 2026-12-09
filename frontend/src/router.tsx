import { createBrowserRouter, Navigate } from 'react-router'
import { RequireLogin } from './auth/RequireLogin'
import { SHOW_FAQ } from './config'
import { Layout } from './components/Layout'
import { ToDetails } from './components/ToDetails'
import { AccountPage } from './pages/AccountPage'
import { GamePage } from './pages/GamePage'
import { HomePage } from './pages/HomePage'
import { InfoPage } from './pages/InfoPage'
import { LibraryPage } from './pages/LibraryPage'
import { LoginPage } from './pages/LoginPage'
import { TvLoginPage } from './pages/TvLoginPage'
import { NotFoundPage } from './pages/NotFoundPage'
import { PlayPage } from './pages/PlayPage'
import { ForgotPasswordPage } from './pages/ForgotPasswordPage'
import { RegisterPage } from './pages/RegisterPage'
import { VerifyEmailPage } from './pages/VerifyEmailPage'

export const router = createBrowserRouter([
  { path: '/', element: <HomePage /> },
  { path: '/login', element: <LoginPage /> },
  // The phone opens this from the TV app's QR code.
  { path: '/tv', element: <TvLoginPage /> },
  { path: '/register', element: <RegisterPage /> },
  { path: '/forgot-password', element: <ForgotPasswordPage /> },
  // The emailed code and link.
  { path: '/verify-email', element: <VerifyEmailPage /> },
  // The emailed link is gone: an old one leads to the code.
  { path: '/reset', element: <Navigate to="/forgot-password" replace /> },
  {
    // The player owns the whole screen: no navigation around the stream.
    path: '/session/:gameId',
    element: (
      <RequireLogin>
        <PlayPage />
      </RequireLogin>
    ),
  },
  {
    element: <Layout />,
    children: [
      // The library is for logged-in players.
      {
        path: '/game/:id',
        element: (
          <RequireLogin>
            <GamePage />
          </RequireLogin>
        ),
      },
      {
        path: '/library',
        element: (
          <RequireLogin>
            <LibraryPage />
          </RequireLogin>
        ),
      },
      // The site's information pages in one: FAQ, About, Legal; the tab is in the hash.
      // The legal texts are open to everyone: the Steam Web API terms ask for a posted
      // policy.
      { path: '/details', element: <InfoPage /> },
      { path: '/info', element: <ToDetails /> },
      // The old addresses keep working: each lands on its tab.
      { path: '/faq', element: <Navigate to={SHOW_FAQ ? '/details#faq' : '/details#about'} replace /> },
      { path: '/about', element: <Navigate to="/details#about" replace /> },
      { path: '/legal', element: <Navigate to="/details#legal" replace /> },
      // The downloads page was folded back into the account.
      { path: '/downloads', element: <Navigate to="/account" replace /> },
      {
        path: '/account',
        element: (
          <RequireLogin>
            <AccountPage />
          </RequireLogin>
        ),
      },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
])
