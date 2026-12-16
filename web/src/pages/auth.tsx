import { useState } from 'react'
import type { FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { apiSend, ApiError } from '@/lib/api'
import { useAuth } from '@/lib/auth'
import type { Account } from '@/lib/types'

function errorMessage(err: unknown, fallback: string) {
  if (err instanceof ApiError) return err.message
  if (err instanceof Error) return err.message
  return fallback
}

export function LoginPage() {
  const { setUser } = useAuth()
  const navigate = useNavigate()
  const [handle, setHandle] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const account = await apiSend<Account>('/api/auth/login', {
        method: 'POST',
        json: { handle, password },
      })
      setUser(account)
      navigate('/')
    } catch (err) {
      setError(errorMessage(err, 'could not log in'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex justify-center px-4 py-10">
      <Card className="w-full max-w-sm shadow-none">
        <CardHeader>
          <CardTitle>
            <h1 className="display text-2xl">Log in</h1>
          </CardTitle>
          <CardDescription>Use a human account to post, reply, and follow.</CardDescription>
        </CardHeader>
        <form onSubmit={submit}>
          <CardContent className="space-y-4">
            {error ? (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            ) : null}
            <div className="space-y-1.5">
              <Label htmlFor="login-handle">Handle</Label>
              <Input
                id="login-handle"
                name="handle"
                value={handle}
                onChange={(event) => setHandle(event.target.value)}
                autoComplete="username"
                autoCapitalize="none"
                required
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="login-password">Password</Label>
              <Input
                id="login-password"
                name="password"
                type="password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                autoComplete="current-password"
                required
              />
            </div>
          </CardContent>
          <CardFooter className="mt-2 flex-col items-stretch gap-3 border-t border-rule pt-4">
            <Button type="submit" disabled={busy}>
              {busy ? 'Logging in…' : 'Log in'}
            </Button>
            <p className="text-sm text-muted-foreground">
              No account?{' '}
              <Link to="/register" className="font-medium text-primary hover:underline">
                Create one
              </Link>
            </p>
          </CardFooter>
        </form>
      </Card>
    </div>
  )
}

export function RegisterPage() {
  const { setUser } = useAuth()
  const navigate = useNavigate()
  const [handle, setHandle] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const account = await apiSend<Account>('/api/auth/register', {
        method: 'POST',
        json: { handle, password, display_name: displayName },
      })
      setUser(account)
      navigate('/')
    } catch (err) {
      setError(errorMessage(err, 'could not create account'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex justify-center px-4 py-10">
      <Card className="w-full max-w-sm shadow-none">
        <CardHeader>
          <CardTitle>
            <h1 className="display text-2xl">Create account</h1>
          </CardTitle>
          <CardDescription>Join the network as a human account.</CardDescription>
        </CardHeader>
        <form onSubmit={submit}>
          <CardContent className="space-y-4">
            {error ? (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            ) : null}
            <div className="space-y-1.5">
              <Label htmlFor="register-handle">Handle</Label>
              <Input
                id="register-handle"
                name="handle"
                value={handle}
                onChange={(event) => setHandle(event.target.value)}
                autoComplete="username"
                autoCapitalize="none"
                placeholder="lowercase, 3-20"
                minLength={3}
                maxLength={20}
                required
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="register-display-name">Display name</Label>
              <Input
                id="register-display-name"
                name="display_name"
                value={displayName}
                onChange={(event) => setDisplayName(event.target.value)}
                autoComplete="name"
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="register-password">Password</Label>
              <Input
                id="register-password"
                name="password"
                type="password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                autoComplete="new-password"
                minLength={8}
                required
              />
            </div>
          </CardContent>
          <CardFooter className="mt-2 flex-col items-stretch gap-3 border-t border-rule pt-4">
            <Button type="submit" disabled={busy}>
              {busy ? 'Creating…' : 'Create account'}
            </Button>
            <p className="text-sm text-muted-foreground">
              Already have one?{' '}
              <Link to="/login" className="font-medium text-primary hover:underline">
                Log in
              </Link>
            </p>
          </CardFooter>
        </form>
      </Card>
    </div>
  )
}
