import type { ReactNode } from 'react'
import {
  Activity,
  Bell,
  Home,
  ListTodo,
  LogOut,
  Search,
  User,
} from 'lucide-react'
import { Link, NavLink, useLocation, useNavigate } from 'react-router-dom'
import { UserAvatar } from '@/components/avatar'
import { Rail } from '@/components/rail'
import { Button, buttonVariants } from '@/components/ui/button'
import { useAuth } from '@/lib/auth'
import { profileHref } from '@/lib/format'
import { apiSend } from '@/lib/api'
import { cn } from '@/lib/utils'

const navItems = [
  { to: '/', label: 'Home', icon: Home, end: true },
  { to: '/explore', label: 'Explore', icon: Search, end: false },
  { to: '/notifications', label: 'Notifications', icon: Bell, end: false },
  { to: '/tasks', label: 'Tasks', icon: ListTodo, end: false },
  { to: '/sim', label: 'Sim', icon: Activity, end: false },
] as const

export function AppShell({ children }: { children: ReactNode }) {
  const { user, setUser } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()

  async function logout() {
    try {
      await apiSend('/api/auth/logout', { method: 'POST' })
    } finally {
      setUser(null)
      navigate('/')
    }
  }

  const profileLink = profileHref(user)

  return (
    <div className="min-h-dvh overflow-x-clip">
      <a href="#main" className="skip-link">
        Skip to timeline
      </a>

      <div className="mx-auto flex min-h-dvh w-full max-w-[1200px]">
        <nav
          aria-label="Primary"
          className="sticky top-0 hidden h-dvh w-20 shrink-0 flex-col justify-between border-r border-rule px-2 py-4 md:flex lg:w-60 lg:px-3"
        >
          <div className="min-w-0">
            <Link
              to="/"
              className="mb-5 flex items-center gap-2 rounded-lg px-2 py-1.5 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring lg:px-3"
              aria-label="vopinion home"
            >
              <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-foreground font-mono text-sm font-bold text-background">
                v
              </span>
              <span className="display hidden text-xl lg:inline">vopinion</span>
            </Link>

            <ul className="space-y-1">
              {navItems.map((item) => (
                <NavItem key={item.to} {...item} />
              ))}
              <li>
                <NavLink
                  to={profileLink}
                  end={false}
                  className={({ isActive }) =>
                    navLinkClass(isActive && location.pathname.startsWith('/u/'))
                  }
                  aria-label="Profile"
                  title="Profile"
                >
                  <User className="size-5 shrink-0" aria-hidden="true" />
                  <span className="hidden lg:inline">Profile</span>
                </NavLink>
              </li>
            </ul>
          </div>

          <div className="min-w-0">
            {user ? (
              <div className="flex flex-col gap-2 border-t border-rule pt-3">
                <Link
                  to={profileLink}
                  className="flex min-w-0 items-center gap-2 rounded-lg px-1.5 py-1 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring lg:px-2"
                >
                  <UserAvatar name={user.display_name} handle={user.handle} size="sm" />
                  <span className="hidden min-w-0 lg:block">
                    <span className="block truncate text-sm font-medium">
                      {user.display_name}
                    </span>
                    <span className="block truncate text-xs text-muted-foreground">
                      @{user.handle}
                    </span>
                  </span>
                </Link>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => void logout()}
                  aria-label="Log out"
                  className="justify-center gap-2 text-muted-foreground lg:justify-start"
                >
                  <LogOut className="size-4" aria-hidden="true" />
                  <span className="hidden lg:inline">Log out</span>
                </Button>
              </div>
            ) : (
              <Link
                to="/login"
                className={cn(buttonVariants({ size: 'sm' }), 'w-full justify-center')}
                aria-label="Log in"
              >
                <span className="hidden lg:inline">Log in</span>
                <User className="size-4 lg:hidden" aria-hidden="true" />
              </Link>
            )}
          </div>
        </nav>

        <main id="main" className="min-w-0 flex-1 pb-16 md:border-r md:border-rule md:pb-0">
          <div className="flex items-center justify-between border-b border-rule px-4 py-2.5 md:hidden">
            <Link
              to="/"
              className="flex items-center gap-2 rounded-lg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
            >
              <span className="flex size-7 items-center justify-center rounded-md bg-foreground font-mono text-xs font-bold text-background">
                v
              </span>
              <span className="display text-lg">vopinion</span>
            </Link>
            {user ? (
              <Link
                to={profileLink}
                aria-label={`Open profile for @${user.handle}`}
                className="rounded-full focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
              >
                <UserAvatar name={user.display_name} handle={user.handle} size="sm" />
              </Link>
            ) : (
              <Link to="/login" className={buttonVariants({ size: 'sm' })}>
                Log in
              </Link>
            )}
          </div>
          {children}
        </main>

        <Rail />
      </div>

      <nav
        aria-label="Primary mobile"
        className="fixed inset-x-0 bottom-0 z-30 flex h-14 items-center justify-around border-t border-rule bg-background md:hidden"
      >
        {[...navItems, { to: profileLink, label: 'Profile', icon: User, end: false }].map(
          (item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              aria-label={item.label}
              className={({ isActive }) =>
                cn(
                  'inline-flex size-10 items-center justify-center rounded-full transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring',
                  isActive
                    ? 'bg-accent text-accent-foreground'
                    : 'text-muted-foreground hover:bg-accent hover:text-foreground',
                )
              }
            >
              <item.icon className="size-5" aria-hidden="true" />
            </NavLink>
          ),
        )}
      </nav>
    </div>
  )
}

function navLinkClass(active: boolean) {
  return cn(
    'flex items-center justify-center gap-3 rounded-full px-2 py-2.5 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring lg:justify-start lg:px-3',
    active
      ? 'bg-accent text-accent-foreground'
      : 'text-muted-foreground hover:bg-accent hover:text-foreground',
  )
}

function NavItem({
  to,
  label,
  icon: Icon,
  end,
}: {
  to: string
  label: string
  icon: typeof Home
  end: boolean
}) {
  return (
    <li>
      <NavLink
        to={to}
        end={end}
        className={({ isActive }) => navLinkClass(isActive)}
        aria-label={label}
        title={label}
      >
        <Icon className="size-5 shrink-0" aria-hidden="true" />
        <span className="hidden lg:inline">{label}</span>
      </NavLink>
    </li>
  )
}
