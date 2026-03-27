import type { ReactNode } from 'react'
import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom'
import { useAuthStore } from './stores/auth'
import Login from './pages/Login'
import LogExplorer from './pages/LogExplorer'
import Hosts from './pages/Hosts'
import HostDetail from './pages/HostDetail'
import MetricsExplorer from './pages/MetricsExplorer'
import Alerts from './pages/Alerts'
import AlertRuleForm from './pages/AlertRuleForm'
import Checks from './pages/Checks'
import NotificationSettings from './pages/NotificationSettings'

function ProtectedRoute({ children }: { children: ReactNode }) {
  const accessToken = useAuthStore((s) => s.accessToken)

  if (!accessToken) {
    return <Navigate to="/login" replace />
  }

  return <>{children}</>
}

function Protected({ children }: { children: ReactNode }) {
  return <ProtectedRoute>{children}</ProtectedRoute>
}

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<Login />} />

        <Route path="/logs" element={<Protected><LogExplorer /></Protected>} />
        <Route path="/hosts" element={<Protected><Hosts /></Protected>} />
        <Route path="/hosts/:id" element={<Protected><HostDetail /></Protected>} />
        <Route path="/metrics" element={<Protected><MetricsExplorer /></Protected>} />
        <Route path="/alerts" element={<Protected><Alerts /></Protected>} />
        <Route path="/alerts/rules/new" element={<Protected><AlertRuleForm /></Protected>} />
        <Route path="/checks" element={<Protected><Checks /></Protected>} />
        <Route path="/settings/notifications" element={<Protected><NotificationSettings /></Protected>} />

        <Route path="/" element={<Navigate to="/logs" replace />} />
        <Route path="*" element={<Navigate to="/logs" replace />} />
      </Routes>
    </BrowserRouter>
  )
}
