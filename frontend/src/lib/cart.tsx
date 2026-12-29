import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react';

export interface CartItemOptionDraft {
  id: string;
  groupName: string;
  name: string;
  priceDeltaMinor: number;
}

export interface CartItemDraft {
  key: string;
  menuItemId: string;
  name: string;
  currency: string;
  basePriceMinor: number;
  quantity: number;
  options: CartItemOptionDraft[];
  specialInstructions: string;
}

interface CartContextValue {
  items: CartItemDraft[];
  idempotencyKey: string;
  estimatedSubtotalMinor: number;
  itemCount: number;
  currency: string;
  addItem: (item: Omit<CartItemDraft, 'key' | 'quantity'>) => void;
  updateQuantity: (key: string, quantity: number) => void;
  removeItem: (key: string) => void;
  clear: () => void;
}

const CartContext = createContext<CartContextValue | null>(null);

function makeKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `cart-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

/**
 * Client-side draft cart only. Prices shown here are untrusted estimates;
 * the backend recalculates every price, tax, and total on order placement.
 */
export function CartProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<CartItemDraft[]>([]);
  const [idempotencyKey, setIdempotencyKey] = useState<string>(() => makeKey());

  const addItem = useCallback((item: Omit<CartItemDraft, 'key' | 'quantity'>) => {
    const sortedOptIDs = item.options
      .map((o) => o.id)
      .sort()
      .join(',');
    const key = `${item.menuItemId}|${sortedOptIDs}|${item.specialInstructions.trim()}`;
    setIdempotencyKey(makeKey());
    setItems((prev) => {
      const existing = prev.find((p) => p.key === key);
      if (existing) {
        return prev.map((p) =>
          p.key === key ? { ...p, quantity: Math.min(50, p.quantity + 1) } : p,
        );
      }
      return [...prev, { ...item, key, quantity: 1 }];
    });
  }, []);

  const updateQuantity = useCallback((key: string, quantity: number) => {
    setIdempotencyKey(makeKey());
    if (quantity <= 0) {
      setItems((prev) => prev.filter((p) => p.key !== key));
      return;
    }
    setItems((prev) =>
      prev.map((p) => (p.key === key ? { ...p, quantity: Math.min(50, quantity) } : p)),
    );
  }, []);

  const removeItem = useCallback((key: string) => {
    setIdempotencyKey(makeKey());
    setItems((prev) => prev.filter((p) => p.key !== key));
  }, []);

  const clear = useCallback(() => {
    setItems([]);
    setIdempotencyKey(makeKey());
  }, []);

  const estimatedSubtotalMinor = useMemo(
    () =>
      items.reduce((sum, item) => {
        const delta = item.options.reduce((d, o) => d + o.priceDeltaMinor, 0);
        return sum + (item.basePriceMinor + delta) * item.quantity;
      }, 0),
    [items],
  );

  const itemCount = useMemo(() => items.reduce((sum, item) => sum + item.quantity, 0), [items]);
  const currency = items[0]?.currency ?? 'INR';

  return (
    <CartContext.Provider
      value={{
        items,
        idempotencyKey,
        estimatedSubtotalMinor,
        itemCount,
        currency,
        addItem,
        updateQuantity,
        removeItem,
        clear,
      }}
    >
      {children}
    </CartContext.Provider>
  );
}

// eslint-disable-next-line react-refresh/only-export-components
export function useCart(): CartContextValue {
  const ctx = useContext(CartContext);
  if (!ctx) {
    throw new Error('useCart must be used within CartProvider.');
  }
  return ctx;
}
