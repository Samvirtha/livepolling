import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { api, getToken, setToken } from '../api/client'
import type { User } from '../api/types'

interface AuthState {
  user: User | null
  ready: boolean // true once the initial /me check finished
  login: (email: string, password: string) => Promise<void>
  signup: (email: string, password: string) => Promise<void>
  logout: () => void
}

const AuthContext = createContext<AuthState | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  // A fresh visitor without a token is ready immediately; with a token we
  // wait for /me to confirm the session is still valid.
  const [ready, setReady] = useState(() => !getToken())

  // Rehydrate the session from a stored token on first load.
  useEffect(() => {
    if (!getToken()) return
    let cancelled = false
    api<User>('/api/auth/me')
      .then((u) => {
        if (!cancelled) setUser(u)
      })
      .catch(() => setToken(''))
      .finally(() => {
        if (!cancelled) setReady(true)
      })
    return () => {
      cancelled = true
    }
  }, [])

  const finish = useCallback((token: string, u: User) => {
    setToken(token)
    setUser(u)
  }, [])

  const login = useCallback(
    async (email: string, password: string) => {
      const res = await api<{ token: string; user: User }>('/api/auth/login', {
        method: 'POST',
        body: { email, password },
      })
      finish(res.token, res.user)
    },
    [finish],
  )

  const signup = useCallback(
    async (email: string, password: string) => {
      const res = await api<{ token: string; user: User }>('/api/auth/signup', {
        method: 'POST',
        body: { email, password },
      })
      finish(res.token, res.user)
    },
    [finish],
  )

  const logout = useCallback(() => {
    setToken('')
    setUser(null)
  }, [])

  const value = useMemo(
    () => ({ user, ready, login, signup, logout }),
    [user, ready, login, signup, logout],
  )
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside AuthProvider')
  return ctx
}
