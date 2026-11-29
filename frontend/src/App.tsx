import { HashRouter } from 'react-router-dom'
import AppRoutes from '@/routes'
import { Toaster } from '@/components/ui/sonner'

export default function App() {
  return (
    <HashRouter>
      <AppRoutes />
      <Toaster />
    </HashRouter>
  )
}
