import { Suspense } from 'react'
import { createBrowserRouter, Navigate, Outlet } from 'react-router'
import { RequireLogin } from '@/entities/viewer'
import { SHOW_FAQ } from '@/shared/config'
import { AppShell, Layout } from '@/widgets/app-shell'
import { AuthStage } from '@/widgets/auth-scene'
import { ToDetails } from './ToDetails'
import { HomePage } from '@/pages/landing'
import { LoginPage } from '@/pages/login'
import { ErrorPage } from '@/pages/error'
import { NotFoundPage } from '@/pages/not-found'
import { lazyPage, pages } from './lazyPages'

// The home page and the login form come with the site; every other page is its own file, fetched
// on the way to it or ahead of it (lazyPages.tsx).
const TvLogin = lazyPage(pages.tv, (m) => m.TvLoginPage)
const Register = lazyPage(pages.register, (m) => m.RegisterPage)
const ForgotPassword = lazyPage(pages.forgot, (m) => m.ForgotPasswordPage)
const VerifyEmail = lazyPage(pages.verify, (m) => m.VerifyEmailPage)
const Play = lazyPage(pages.play, (m) => m.PlayPage)
const DemoPlay = lazyPage(pages.play, (m) => m.DemoPlayPage)
const Demo = lazyPage(pages.demo, (m) => m.DemoPage)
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
      {
        // The sign-in, verification and TV screens share one stage, kept while moving between
        // them: only the form changes.
        element: (
          <AuthStage>
            <Suspense fallback={null}>
              <Outlet />
            </Suspense>
          </AuthStage>
        ),
        children: [
          { path: '/login', element: <LoginPage /> },
          { path: '/register', element: <Register /> },
          { path: '/forgot-password', element: <ForgotPassword /> },
          // The phone opens this from the TV app's QR code.
          { path: '/tv', element: <TvLogin /> },
          // The emailed code and link.
          { path: '/verify-email', element: <VerifyEmail /> },
        ],
      },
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
          // The demo is one game, so its old page is the demo itself.
          { path: '/demo/game/:id', element: <Navigate to="/demo" replace /> },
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
