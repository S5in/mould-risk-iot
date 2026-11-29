import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { useAuth } from './auth'
import LoginPage from './pages/LoginPage'
import RoomsPage from './pages/RoomsPage'
import RoomPage from './pages/RoomPage'

// Which page to show for which address. Signed-out users can only reach /login.
export default function App() {
  const { signedIn } = useAuth()
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={signedIn ? <Navigate to="/" replace /> : <LoginPage />} />
        <Route path="/" element={signedIn ? <RoomsPage /> : <Navigate to="/login" replace />} />
        <Route path="/rooms/:id" element={signedIn ? <RoomPage /> : <Navigate to="/login" replace />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  )
}