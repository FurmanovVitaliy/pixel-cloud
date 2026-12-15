import { createBrowserRouter, Navigate } from 'react-router'
import { RequireLogin } from './auth/RequireLogin'
import { SHOW_FAQ } from './config'
import { AppShell } from './components/AppShell'
import { Layout } from './components/Layout'
import { ToDetails } from './components/ToDetails'
import { HomePage } from './pages/HomePage'
import { LoginPage } from './pages/LoginPage'
import { ErrorPage } from './pages/ErrorPage'
import { NotFoundPage } from './pages/NotFoundPage'
import { lazyPage, pages } from './nav/pages'

// The home page and the login form come with the site; every other page is its own file, fetched
// on the way to it or ahead of it (nav/pages.tsx).
const TvLogin = lazyPage(pages.tv, (m) => m.TvLoginPage)
const Register = lazyPage(pages.register, (m) => m.RegisterPage)
const ForgotPassword = lazyPage(pages.forgot, (m) => m.ForgotPasswordPage)
const VerifyEmail = lazyPage(pages.verify, (m) => m.VerifyEmailPage)
const Play = lazyPage(pages.play, (m) => m.PlayPage)
const DemoPlay = lazyPage(pages.play, (m) => m.DemoPlayPage)
const Demo = lazyPage(pages.demo, (m) => m.DemoPage)
const DemoGame = lazyPage(pages.demo, (m) => m.DemoGamePage)
const Game = lazyPage(pages.game, (m) => m.GamePage)
const Library = lazyPage(pages.library, (m) => m.LibraryPage)
const Info = lazyPage(pages.info, (m) => m.InfoPage)
const Account = lazyPage(pages.account, (m) => m.AccountPage)

export const router = createBrowserRouter([
  {
    element: <AppShell />,
    // A page that throws while it draws gets the site's own error screen.
    errorElement: <ErrorPage />,
    children: [
      { path: '/', element: <HomePage /> },
      { path: '/login', element: <LoginPage /> },
      // The phone opens this from the TV app's QR code.
      { path: '/tv', element: <TvLogin /> },
      { path: '/register', element: <Register /> },
      {
        path: '/forgot-password',
        element: <ForgotPassword />,
      },
      // The emailed code and link.
      { path: '/verify-email', element: <VerifyEmail /> },
      // The emailed link is gone: an old one leads to the code.
      { path: '/reset', element: <Navigate to="/forgot-password" replace /> },
      {
        // The player owns the whole screen: no navigation around the stream.
        path: '/session/:gameId',
        element: (
          <RequireLogin>
            <Play />
          </RequireLogin>
        ),
      },
      {
        // Anonymous demo session stream without login or saved games.
        path: '/demo/session/:gameId',
        element: <DemoPlay />,
      },
      {
        element: <Layout />,
        children: [
          { path: '/demo', element: <Demo /> },
          { path: '/demo/game/:id', element: <DemoGame /> },
          // The library is for logged-in players.
          {
            path: '/game/:id',
            element: (
              <RequireLogin>
                <Game />
              </RequireLogin>
            ),
          },
          {
            path: '/library',
            element: (
              <RequireLogin>
                <Library />
              </RequireLogin>
            ),
          },
          // The site's information pages in one: FAQ, About, Legal; the tab is in the hash.
          // The legal texts are open to everyone: the Steam Web API terms ask for a posted
          // policy.
          { path: '/details', element: <Info /> },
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
                <Account />
              </RequireLogin>
            ),
          },
          { path: '*', element: <NotFoundPage /> },
        ],
      },
    ],
  },
])
