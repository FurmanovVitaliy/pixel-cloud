import { Outlet } from 'react-router'
import { InstallHint } from './InstallHint'
import { Nav } from './Nav'

// The page fills exactly the screen below the navigation, without a page scroll.
export function Layout() {
  return (
    <div className="flex h-dvh flex-col overflow-hidden">
      <Nav />
      <InstallHint />
      <main className="mx-auto min-h-0 w-full max-w-[1600px] flex-1 px-5 sm:px-10 lg:px-20 ultra:max-w-[2400px]">
        <Outlet />
      </main>
    </div>
  )
}
