import type { ReactNode } from 'react'
import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom'
import { useAuthStore } from './stores/auth'
import Login from './pages/Login'
import LogExplorer from './pages/LogExplorer'

function ProtectedRoute({ children }: { children: ReactNode }) {
  const accessToken = useAuthStore((s) => s.accessToken)

  if (!accessToken) {
    return <Navigate to="/login" replace />
  }

  return <>{children}</>
}

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route
          path="/logs"
          element={
            <ProtectedRoute>
              <LogExplorer />
            </ProtectedRoute>
          }
        />
        <Route path="/" element={<Navigate to="/logs" replace />} />
        <Route path="*" element={<Navigate to="/logs" replace />} />
      </Routes>
    </BrowserRouter>
  )
}
