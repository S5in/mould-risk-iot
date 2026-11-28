// auth.tsx: remembers whether the user is signed in and shares that with
// every page through React context.
import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { api, setUnauthorisedHandler, tokenStore } from './api'

type Auth = {
  signedIn: boolean
  login: (email: string, password: string) => Promise<void>
  logout: () => void
}

const AuthContext = createContext<Auth | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  // Signed in if a token survived a page refresh.
  const [signedIn, setSignedIn] = useState(() => tokenStore.get() !== null)

  // If any API call gets a 401 (token expired or invalid), show the login page.
  useEffect(() => setUnauthorisedHandler(() => setSignedIn(false)), [])

  async function login(email: string, password: string) {
    const { token } = await api.login(email, password) // throws ApiError on 401
    tokenStore.set(token)
    setSignedIn(true)
  }

  function logout() {
    tokenStore.clear()
    setSignedIn(false)
  }

  return <AuthContext.Provider value={{ signedIn, login, logout }}>{children}</AuthContext.Provider>
}

export function useAuth(): Auth {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside <AuthProvider>')
  return ctx
}