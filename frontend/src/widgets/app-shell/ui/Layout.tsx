import { Outlet } from 'react-router'
import { InstallHint } from './InstallHint'

// The page fills exactly the screen between the top bar (or portrait top safe area) and the
// bottom dock, without a page scroll. On an ultrawide screen the column is the bar's (--col-ultra),
// so their edges stand on one line.
export function Layout() {
  return (
    <div className="flex h-full flex-col overflow-hidden pt-(--nav-h) pb-(--dock-h) dock:pt-[env(safe-area-inset-top)]">
      <InstallHint />
      <main className="mx-auto min-h-0 w-full max-w-[1600px] flex-1 px-5 sm:px-10 lg:px-20 ultra:max-w-(--col-ultra)">
        <Outlet />
      </main>
    </div>
  )
}
