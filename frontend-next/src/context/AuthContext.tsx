'use client'

import React, { createContext, useCallback, useContext, useEffect, useState, ReactNode } from 'react'
import {
  AUTH_CHANGED_EVENT,
  AUTH_STORAGE_KEY,
  AuthUser,
  fetchMe,
  loadSession,
  loginRequest,
  registerRequest,
  saveSession,
} from '@/utils/authApi'
import { clearLocalAccountProgress, syncProgressWithAccount } from '@/utils/progressSync'

interface AuthContextType {
  user: AuthUser | null
  isLoggedIn: boolean
  isReady: boolean
  login: (email: string, password: string) => Promise<void>
  register: (name: string, email: string, password: string) => Promise<void>
  logout: () => void
}

const AuthContext = createContext<AuthContextType | undefined>(undefined)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<AuthUser | null>(null)
  const [isReady, setIsReady] = useState(false)

  // Load the saved session, then confirm the token with the server when it is reachable.
  useEffect(() => {
    const syncFromStorage = () => setUser(loadSession()?.user ?? null)
    syncFromStorage()
    setIsReady(true)

    if (loadSession()) {
      fetchMe().then((me) => {
        if (me === null) {
          saveSession(null)
        } else if (me) {
          const session = loadSession()
          if (session) saveSession({ ...session, user: me })
          // Pull progress made on other devices and push anything recorded here.
          syncProgressWithAccount(me.id)
        }
      })
    }

    const onStorage = (e: StorageEvent) => {
      if (e.key === null || e.key === AUTH_STORAGE_KEY) syncFromStorage()
    }
    window.addEventListener(AUTH_CHANGED_EVENT, syncFromStorage)
    window.addEventListener('storage', onStorage)
    return () => {
      window.removeEventListener(AUTH_CHANGED_EVENT, syncFromStorage)
      window.removeEventListener('storage', onStorage)
    }
  }, [])

  const login = useCallback(async (email: string, password: string) => {
    const session = await loginRequest(email, password)
    saveSession(session)
    await syncProgressWithAccount(session.user.id)
  }, [])

  const register = useCallback(async (name: string, email: string, password: string) => {
    const session = await registerRequest(name, email, password)
    saveSession(session)
    await syncProgressWithAccount(session.user.id)
  }, [])

  const logout = useCallback(() => {
    saveSession(null)
    clearLocalAccountProgress()
  }, [])

  return (
    <AuthContext.Provider value={{ user, isLoggedIn: user !== null, isReady, login, register, logout }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth(): AuthContextType {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
