import { BrowserRouter, Route, Routes } from 'react-router-dom';
import { AppShell } from './components/layout/AppShell';
import { RequireStaff, StaffNav } from './components/layout/StaffLayout';
import { AuthProvider } from './lib/auth';
import { AdminStaffPage } from './pages/AdminStaffPage';
import { HomePage } from './pages/HomePage';
import { NotFoundPage } from './pages/NotFoundPage';
import { QrLandingPage } from './pages/QrLandingPage';
import { StaffLoginPage } from './pages/StaffLoginPage';
import { TablesPage } from './pages/TablesPage';

export function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <AppShell>
          <Routes>
            <Route path="/" element={<HomePage />} />
            <Route path="/q/:qrToken" element={<QrLandingPage />} />
            <Route path="/staff/login" element={<StaffLoginPage />} />
            <Route
              path="/staff/tables"
              element={
                <RequireStaff roles={['ADMIN', 'WAITER', 'KITCHEN']}>
                  <StaffNav>
                    <TablesPage />
                  </StaffNav>
                </RequireStaff>
              }
            />
            <Route
              path="/admin/tables"
              element={
                <RequireStaff roles={['ADMIN']}>
                  <StaffNav>
                    <TablesPage />
                  </StaffNav>
                </RequireStaff>
              }
            />
            <Route
              path="/admin/staff"
              element={
                <RequireStaff roles={['ADMIN']}>
                  <StaffNav>
                    <AdminStaffPage />
                  </StaffNav>
                </RequireStaff>
              }
            />
            <Route path="*" element={<NotFoundPage />} />
          </Routes>
        </AppShell>
      </AuthProvider>
    </BrowserRouter>
  );
}
export default App;
