import { lazy, Suspense } from 'react'
import { Navigate, Route, Routes } from 'react-router-dom'
import AppLayout from '@/layouts/AppLayout'
import AssetsPage from '@/pages/assets'
import CreatePage from '@/pages/create'
import HistoryPage from '@/pages/history'
import ProjectsPage from '@/pages/projects'
import SettingsPage from '@/pages/settings'

const InspirationPage = lazy(() => import('@/pages/inspiration'))

export default function AppRoutes() {
  return (
    <Routes>
      <Route element={<AppLayout />}>
        <Route index element={<Navigate to="/create" replace />} />
        <Route path="create" element={<CreatePage />} />
        <Route path="inspiration" element={<Suspense fallback={<p role="status" className="p-6 text-xs text-muted-foreground">正在打开灵感中心…</p>}>
          <InspirationPage />
        </Suspense>} />
        <Route path="assets" element={<AssetsPage />} />
        <Route path="projects" element={<ProjectsPage />} />
        <Route path="history" element={<HistoryPage />} />
        <Route path="settings" element={<SettingsPage />} />
        <Route path="*" element={<Navigate to="/create" replace />} />
      </Route>
    </Routes>
  )
}
