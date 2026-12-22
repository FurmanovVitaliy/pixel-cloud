import { Outlet } from 'react-router'
import { InstallHint } from './InstallHint'

// The page fills exactly the screen below the navigation, without a page scroll. The bar itself
// is drawn by the shell, over this padding, so a transition can slide the page under it. On an
// ultrawide screen the column is the bar's (--col-ultra), so their edges stand on one line.
export function Layout() {
  return (
    <div className="flex h-full flex-col overflow-hidden pt-(--nav-h)">
      <InstallHint />
      <main className="mx-auto min-h-0 w-full max-w-[1600px] flex-1 px-5 sm:px-10 lg:px-20 ultra:max-w-(--col-ultra)">
        <Outlet />
      </main>
    </div>
  )
}
