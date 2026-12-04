'use client'

import React, { useState } from 'react'
import { useRouter } from 'next/navigation'
import { LogIn, UserPlus, Loader2, Info } from 'lucide-react'
import { useAuth } from '@/context/AuthContext'
import { useLanguage } from '@/context/LanguageContext'

type Mode = 'login' | 'register'

export default function LoginPage() {
  const router = useRouter()
  const { t } = useLanguage()
  const { login, register } = useAuth()

  const [mode, setMode] = useState<Mode>('login')
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const switchMode = (next: Mode) => {
    setMode(next)
    setError(null)
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)
    setSubmitting(true)
    try {
      if (mode === 'login') {
        await login(email, password)
      } else {
        await register(name, email, password)
      }
      router.push('/')
    } catch (err) {
      setError(err instanceof TypeError ? t('auth.backend_down') : (err as Error).message)
    } finally {
      setSubmitting(false)
    }
  }

  const inputClass =
    'w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white/90 dark:bg-slate-900/80 px-3.5 py-2.5 text-sm text-slate-900 dark:text-slate-100 placeholder:text-slate-400 focus:outline-none focus:ring-2 focus:ring-sky-500/60'

  return (
    <main className="w-full max-w-md mx-auto px-4 py-12">
      <div className="rounded-3xl bg-white/90 dark:bg-slate-900/85 backdrop-blur-xl border border-slate-200 dark:border-slate-800 shadow-xl p-6 sm:p-8">
        <div role="tablist" className="grid grid-cols-2 gap-1 p-1 rounded-2xl bg-slate-100 dark:bg-slate-800/80 mb-6">
          {(['login', 'register'] as const).map((m) => (
            <button
              key={m}
              type="button"
              role="tab"
              aria-selected={mode === m}
              onClick={() => switchMode(m)}
              className={`py-2 rounded-xl text-sm font-bold transition ${
                mode === m
                  ? 'bg-white dark:bg-slate-950 text-sky-700 dark:text-sky-300 shadow-sm'
                  : 'text-slate-500 hover:text-slate-800 dark:hover:text-slate-200'
              }`}
            >
              {m === 'login' ? t('auth.login_tab') : t('auth.register_tab')}
            </button>
          ))}
        </div>

        <h1 className="text-xl font-black text-slate-900 dark:text-white">
          {mode === 'login' ? t('auth.title_login') : t('auth.title_register')}
        </h1>
        <p className="mt-1 text-sm text-slate-500 dark:text-slate-400">{t('auth.subtitle')}</p>

        <form onSubmit={handleSubmit} className="mt-6 space-y-4">
          {mode === 'register' && (
            <label className="block">
              <span className="text-xs font-bold text-slate-600 dark:text-slate-300">{t('auth.name')}</span>
              <input
                type="text"
                required
                maxLength={100}
                autoComplete="name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={t('auth.name_placeholder')}
                className={`${inputClass} mt-1`}
              />
            </label>
          )}

          <label className="block">
            <span className="text-xs font-bold text-slate-600 dark:text-slate-300">{t('auth.email')}</span>
            <input
              type="email"
              required
              autoComplete="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="nama@email.com"
              className={`${inputClass} mt-1`}
            />
          </label>

          <label className="block">
            <span className="text-xs font-bold text-slate-600 dark:text-slate-300">{t('auth.password')}</span>
            <input
              type="password"
              required
              minLength={8}
              autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className={`${inputClass} mt-1`}
            />
            {mode === 'register' && (
              <span className="mt-1 block text-[11px] text-slate-400">{t('auth.password_hint')}</span>
            )}
          </label>

          {error && (
            <p role="alert" className="rounded-xl bg-red-50 dark:bg-red-950/50 border border-red-200 dark:border-red-900 px-3 py-2 text-sm text-red-700 dark:text-red-300">
              {error}
            </p>
          )}

          <button
            type="submit"
            disabled={submitting}
            className="w-full flex items-center justify-center gap-2 rounded-xl bg-sky-600 hover:bg-sky-700 disabled:opacity-60 text-white font-bold py-2.5 text-sm transition"
          >
            {submitting ? (
              <Loader2 className="w-4 h-4 animate-spin" />
            ) : mode === 'login' ? (
              <LogIn className="w-4 h-4" />
            ) : (
              <UserPlus className="w-4 h-4" />
            )}
            <span>
              {submitting
                ? t('auth.submitting')
                : mode === 'login'
                ? t('auth.submit_login')
                : t('auth.submit_register')}
            </span>
          </button>
        </form>

        <p className="mt-4 text-center text-xs text-slate-500">
          {mode === 'login' ? t('auth.no_account') : t('auth.have_account')}{' '}
          <button
            type="button"
            onClick={() => switchMode(mode === 'login' ? 'register' : 'login')}
            className="font-bold text-sky-600 dark:text-sky-400 hover:underline"
          >
            {mode === 'login' ? t('auth.register_tab') : t('auth.login_tab')}
          </button>
        </p>

        <p className="mt-6 flex gap-2 text-[11px] text-slate-400">
          <Info className="w-3.5 h-3.5 shrink-0 mt-0.5" />
          <span>{t('auth.offline_note')}</span>
        </p>
      </div>
    </main>
  )
}
