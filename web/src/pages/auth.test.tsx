import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { useAuth } from '@/lib/auth'
import { LoginPage, RegisterPage } from './auth'
import { apiError, dan, installFetch, json, renderWithAuth, withMe } from '@/test/harness'

function Home() {
  const { user } = useAuth()
  return <div>{'home ' + (user?.handle ?? 'anon')}</div>
}

function pages() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/register" element={<RegisterPage />} />
      <Route path="/" element={<Home />} />
    </Routes>
  )
}

describe('auth pages', () => {
  it('logs in and returns home', async () => {
    const user = userEvent.setup()
    const { calls } = installFetch(withMe(null, { 'POST /api/auth/login': () => json(dan) }))
    renderWithAuth(pages(), { route: '/login' })
    await user.type(screen.getByLabelText('Handle'), 'dan')
    await user.type(screen.getByLabelText('Password'), 'password123')
    await user.click(screen.getByRole('button', { name: 'Log in' }))
    expect(await screen.findByText('home dan')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(true)
  })

  it('shows an error on invalid credentials', async () => {
    const user = userEvent.setup()
    installFetch(withMe(null, { 'POST /api/auth/login': () => apiError(401, 'invalid credentials') }))
    renderWithAuth(pages(), { route: '/login' })
    await user.type(screen.getByLabelText('Handle'), 'dan')
    await user.type(screen.getByLabelText('Password'), 'wrongpass')

    await user.click(screen.getByRole('button', { name: 'Log in' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('invalid credentials')
  })


  it('registers a new account and returns home', async () => {
    const user = userEvent.setup()
    const { calls } = installFetch(withMe(null, { 'POST /api/auth/register': () => json(dan) }))
    renderWithAuth(pages(), { route: '/register' })
    await user.type(screen.getByLabelText('Handle'), 'newbie')
    await user.type(screen.getByLabelText('Display name'), 'Newbie')
    await user.type(screen.getByLabelText('Password'), 'password123')
    await user.click(screen.getByRole('button', { name: 'Create account' }))
    expect(await screen.findByText('home dan')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(true)
  })
})
