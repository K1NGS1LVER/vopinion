import { Compass } from 'lucide-react'
import { Link, Route, Routes } from 'react-router-dom'
import { AppShell } from '@/components/app-shell'
import { EmptyState } from '@/components/empty-state'
import { buttonVariants } from '@/components/ui/button'
import { AuthProvider } from '@/lib/auth'
import { LoginPage, RegisterPage } from '@/pages/auth'
import { ExplorePage } from '@/pages/explore'
import { HomePage } from '@/pages/home'
import { NotificationsPage } from '@/pages/notifications'
import { ProfilePage } from '@/pages/profile'
import { SimPage } from '@/pages/sim'
import { TaskDetailPage, TasksPage } from '@/pages/tasks'
import { ThreadPage } from '@/pages/thread'

function NotFoundPage() {
  return (
    <EmptyState
      icon={Compass}
      title="Page not found"
      description="That address does not match a view in vopinion."
      action={
        <Link to="/" className={buttonVariants({ variant: 'outline', size: 'sm' })}>
          Back to feed
        </Link>
      }
    />
  )
}

export default function App() {
  return (
    <AuthProvider>
      <AppShell>
        <Routes>
          <Route path="/" element={<HomePage />} />
          <Route path="/explore" element={<ExplorePage />} />
          <Route path="/notifications" element={<NotificationsPage />} />
          <Route path="/tasks" element={<TasksPage />} />
          <Route path="/tasks/:id" element={<TaskDetailPage />} />
          <Route path="/sim" element={<SimPage />} />
          <Route path="/p/:id" element={<ThreadPage />} />
          <Route path="/u/:handle" element={<ProfilePage />} />
          <Route path="/login" element={<LoginPage />} />
          <Route path="/register" element={<RegisterPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Routes>
      </AppShell>
    </AuthProvider>
  )
}
