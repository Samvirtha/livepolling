import { Navigate, Route, Routes, useLocation } from 'react-router-dom'
import type { ReactNode } from 'react'
import { AuthProvider, useAuth } from './context/AuthContext'
import { Login } from './pages/Login'
import { Dashboard } from './pages/Dashboard'
import { PollPage } from './pages/Poll'
import { Presenter } from './pages/Presenter'

// RequireAuth holds navigation until the initial /me check resolves, so a
// refresh with a valid token doesn't bounce the user to /login.
function RequireAuth({ children }: { children: ReactNode }) {
  const { user, ready } = useAuth()
  const location = useLocation()
  if (!ready) return <main className="auth-page"><p className="muted">Loading…</p></main>
  if (!user) return <Navigate to="/login" replace state={{ from: location }} />
  return <>{children}</>
}

function Home() {
  const { user, ready } = useAuth()
  if (!ready) return <main className="auth-page"><p className="muted">Loading…</p></main>
  return <Navigate to={user ? '/dashboard' : '/login'} replace />
}

export default function App() {
  return (
    <AuthProvider>
      <Routes>
        <Route path="/" element={<Home />} />
        <Route path="/login" element={<Login />} />
        <Route
          path="/dashboard"
          element={
            <RequireAuth>
              <Dashboard />
            </RequireAuth>
          }
        />
        {/* Shared poll links require a signed-in session: visitors land on
            /login first (RequireAuth), then bounce back here after auth.
            A cached token is validated via /me, so returning users skip
            straight to the poll. */}
        <Route
          path="/p/:id"
          element={
            <RequireAuth>
              <PollPage />
            </RequireAuth>
          }
        />
        <Route
          path="/p/:id/present"
          element={
            <RequireAuth>
              <Presenter />
            </RequireAuth>
          }
        />
        <Route
          path="*"
          element={
            <main className="poll-page">
              <div className="panel state-card">
                <h1>Page not found</h1>
                <p className="muted">That link doesn't point anywhere.</p>
              </div>
            </main>
          }
        />
      </Routes>
    </AuthProvider>
  )
}
