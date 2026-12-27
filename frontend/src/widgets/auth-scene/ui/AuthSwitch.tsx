import { ChevronLeft } from 'lucide-react'
import { Link, useLocation } from 'react-router'

export function AuthSwitch() {
  const { pathname } = useLocation()
  const login = pathname === '/login'
  return (
    <nav className="auth-switch" aria-label="Account">
      {pathname === '/forgot-password' ? (
        <Link to="/login">
          <ChevronLeft aria-hidden size={16} /> Back to log in
        </Link>
      ) : (
        <>
          {login ? 'New to PixelCloud?' : 'Already have an account?'}
          <Link to={login ? '/register' : '/login'} replace>
            {login ? 'Sign up' : 'Log in'}
          </Link>
        </>
      )}
    </nav>
  )
}
