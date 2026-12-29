import { BrowserRouter, Route, Routes } from 'react-router-dom';
import { AppShell } from './components/layout/AppShell';
import { RequireStaff, StaffNav } from './components/layout/StaffLayout';
import { AuthProvider } from './lib/auth';
import { CartProvider } from './lib/cart';
import { AdminMenuPage } from './pages/AdminMenuPage';
import { AdminStaffPage } from './pages/AdminStaffPage';
import { CartPage } from './pages/CartPage';
import { GuestMenuPage } from './pages/GuestMenuPage';
import { HomePage } from './pages/HomePage';
import { KitchenPage } from './pages/KitchenPage';
import { NotFoundPage } from './pages/NotFoundPage';
import { OrdersPage } from './pages/OrdersPage';
import { QrLandingPage } from './pages/QrLandingPage';
import { StaffLoginPage } from './pages/StaffLoginPage';
import { TablesPage } from './pages/TablesPage';
import { WaiterOrdersPage } from './pages/WaiterOrdersPage';

export function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <CartProvider>
          <AppShell>
            <Routes>
              <Route path="/" element={<HomePage />} />
              <Route path="/q/:qrToken" element={<QrLandingPage />} />
              <Route path="/menu" element={<GuestMenuPage />} />
              <Route path="/cart" element={<CartPage />} />
              <Route path="/orders" element={<OrdersPage />} />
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
                path="/staff/orders"
                element={
                  <RequireStaff roles={['ADMIN', 'WAITER']}>
                    <StaffNav>
                      <WaiterOrdersPage />
                    </StaffNav>
                  </RequireStaff>
                }
              />
              <Route
                path="/staff/kitchen"
                element={
                  <RequireStaff roles={['ADMIN', 'KITCHEN']}>
                    <StaffNav>
                      <KitchenPage />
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
                path="/admin/menu"
                element={
                  <RequireStaff roles={['ADMIN']}>
                    <StaffNav>
                      <AdminMenuPage />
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
        </CartProvider>
      </AuthProvider>
    </BrowserRouter>
  );
}
export default App;
