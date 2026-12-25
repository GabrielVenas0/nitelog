import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import {
  Projects,
  ForYou,
  Login,
  Register,
  NotFound,
  ConfigView,
  ProjectMembers,
  ProjectSettings,
  Admin,
} from '@/pages'
import {
  Layout,
  ProtectedRoute,
  CreateModal,
  ProjectLayout,
  Kanban,
} from '@/components'
import { AuthProvider, ThemeProvider, ToastProvider } from '@/context'

export default function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <ThemeProvider>
          <ToastProvider>
            <Routes>
              <Route path='/login' element={<Login />}></Route>
              <Route path='/register' element={<Register />}></Route>

              <Route element={<ProtectedRoute />}>
                <Route path='/' element={<Layout />}>
                  <Route path='/foryou' element={<ForYou />}></Route>
                  <Route path='/projects' element={<Projects />}></Route>
                  <Route path='/create' element={<CreateModal />}></Route>
                  <Route path='/config' element={<ConfigView />}></Route>
                  <Route path='/admin' element={<Admin />}></Route>
                </Route>
                <Route path='/projects/:id' element={<ProjectLayout />}>
                  <Route
                    index
                    element={<Navigate to='kanban' replace />}
                  ></Route>
                  <Route
                    path='/projects/:id/kanban'
                    element={<Kanban />}
                  ></Route>
                  <Route
                    path='/projects/:id/members'
                    element={<ProjectMembers />}
                  ></Route>
                  <Route
                    path='/projects/:id/settings'
                    element={<ProjectSettings />}
                  ></Route>
                </Route>
              </Route>

              <Route path='*' element={<NotFound />}></Route>
            </Routes>
          </ToastProvider>
        </ThemeProvider>
      </AuthProvider>
    </BrowserRouter>
  )
}
