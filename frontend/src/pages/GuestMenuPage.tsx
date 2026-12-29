import { useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { StatusBadge } from '../components/ui/StatusBadge';
import {
  ApiError,
  fetchCurrentTableSession,
  fetchGuestMenu,
  fetchMenuItemDetail,
  type CustomizationGroup,
  type GuestMenuView,
  type GuestSessionView,
  type MenuItem,
} from '../lib/api';
import { useCart } from '../lib/cart';
import { formatMoneyMinor } from '../lib/money';

export function GuestMenuPage() {
  const { addItem, itemCount, estimatedSubtotalMinor, currency } = useCart();
  const [session, setSession] = useState<GuestSessionView | null>(null);
  const [menu, setMenu] = useState<GuestMenuView | null>(null);
  const [selectedCat, setSelectedCat] = useState<string>('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [detail, setDetail] = useState<MenuItem | null>(null);
  const [selectedOptions, setSelectedOptions] = useState<Record<string, string[]>>({});
  const [itemNote, setItemNote] = useState('');
  const [detailError, setDetailError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const current = await fetchCurrentTableSession(controller.signal);
        if (!current || current.status !== 'ACTIVE') {
          setError('Please scan your table QR code and enter your activation key first.');
          setLoading(false);
          return;
        }
        setSession(current);
        const view = await fetchGuestMenu(current.restaurant_id, undefined, controller.signal);
        setMenu(view);
      } catch (err) {
        if (!controller.signal.aborted) {
          setError(err instanceof ApiError ? err.message : 'Unable to load menu.');
        }
      } finally {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      }
    })();
    return () => controller.abort();
  }, []);

  async function openItem(itemId: string) {
    setDetailError(null);
    setSelectedOptions({});
    setItemNote('');
    try {
      const full = await fetchMenuItemDetail(itemId);
      setDetail(full);
    } catch (err) {
      setDetailError(err instanceof Error ? err.message : 'Unable to load item details.');
    }
  }

  function handleAddToCart() {
    if (!detail || missingRequired) {
      return;
    }
    const chosenOptions = (detail.customization_groups ?? []).flatMap((group) => {
      const picked = new Set(selectedOptions[group.id] ?? []);
      return group.options
        .filter((opt) => picked.has(opt.id))
        .map((opt) => ({
          id: opt.id,
          groupName: group.name,
          name: opt.name,
          priceDeltaMinor: opt.price_delta_minor,
        }));
    });
    addItem({
      menuItemId: detail.id,
      name: detail.name,
      currency: detail.currency,
      basePriceMinor: detail.price_minor,
      options: chosenOptions,
      specialInstructions: itemNote.trim(),
    });
    setDetail(null);
    setItemNote('');
  }

  function toggleOption(group: CustomizationGroup, optionId: string) {
    setSelectedOptions((prev) => {
      const current = prev[group.id] ?? [];
      if (group.selection_type === 'SINGLE') {
        return { ...prev, [group.id]: [optionId] };
      }
      if (current.includes(optionId)) {
        return { ...prev, [group.id]: current.filter((id) => id !== optionId) };
      }
      if (current.length >= group.max_select) {
        return prev;
      }
      return { ...prev, [group.id]: [...current, optionId] };
    });
  }

  const estimateMinor = useMemo(() => {
    if (!detail) {
      return 0;
    }
    let total = detail.price_minor;
    for (const g of detail.customization_groups ?? []) {
      const picked = new Set(selectedOptions[g.id] ?? []);
      for (const opt of g.options) {
        if (picked.has(opt.id)) {
          total += opt.price_delta_minor;
        }
      }
    }
    return total;
  }, [detail, selectedOptions]);

  const missingRequired = useMemo(() => {
    if (!detail) {
      return false;
    }
    return (detail.customization_groups ?? []).some(
      (g) => (selectedOptions[g.id] ?? []).length < g.min_select,
    );
  }, [detail, selectedOptions]);

  if (loading) {
    return (
      <Card>
        <p className="text-sm text-stone-600">Loading menu…</p>
      </Card>
    );
  }

  if (error || !menu || !session) {
    return (
      <Card className="text-center">
        <StatusBadge label="Table required" tone="warning" />
        <p className="mt-3 text-sm text-stone-700">{error ?? 'No active table session.'}</p>
      </Card>
    );
  }

  const visibleCategories = selectedCat
    ? menu.categories.filter((c) => c.id === selectedCat)
    : menu.categories;

  return (
    <div className="space-y-4">
      <Card className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-lg font-bold text-stone-900">{session.restaurant_name}</h1>
          <p className="text-xs font-medium text-amber-700">{session.table.display_name}</p>
        </div>
        <div className="flex items-center gap-2">
          <Link to="/orders" className="text-xs font-semibold text-stone-600 hover:text-amber-700">
            My Orders
          </Link>
          <StatusBadge label="Active" tone="success" />
        </div>
      </Card>

      <div className="flex gap-2 overflow-x-auto pb-1">
        <button
          type="button"
          onClick={() => setSelectedCat('')}
          className={`shrink-0 rounded-full px-3.5 py-1.5 text-xs font-semibold ${
            selectedCat === ''
              ? 'bg-amber-600 text-white'
              : 'bg-white text-stone-700 ring-1 ring-stone-200'
          }`}
        >
          All
        </button>
        {menu.categories.map((cat) => (
          <button
            key={cat.id}
            type="button"
            onClick={() => setSelectedCat(cat.id)}
            className={`shrink-0 rounded-full px-3.5 py-1.5 text-xs font-semibold ${
              selectedCat === cat.id
                ? 'bg-amber-600 text-white'
                : 'bg-white text-stone-700 ring-1 ring-stone-200'
            }`}
          >
            {cat.name}
          </button>
        ))}
      </div>

      {detailError && (
        <div
          role="alert"
          className="rounded-xl border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-800"
        >
          {detailError}
        </div>
      )}

      {detail && (
        <Card className="border-amber-300 bg-amber-50/30">
          <div className="flex items-start justify-between gap-3">
            <div>
              <h2 className="text-lg font-bold text-stone-900">{detail.name}</h2>
              {detail.description && (
                <p className="mt-0.5 text-sm text-stone-600">{detail.description}</p>
              )}
            </div>
            <Button
              variant="secondary"
              className="px-3 py-1 text-xs"
              onClick={() => setDetail(null)}
            >
              Close
            </Button>
          </div>

          <div className="mt-4 space-y-4">
            {(detail.customization_groups ?? []).map((group) => {
              const picked = selectedOptions[group.id] ?? [];
              return (
                <div key={group.id}>
                  <div className="flex items-center justify-between">
                    <p className="text-sm font-semibold text-stone-900">{group.name}</p>
                    <StatusBadge
                      label={group.required ? 'Required' : `Up to ${group.max_select}`}
                      tone={group.required ? 'warning' : 'neutral'}
                    />
                  </div>
                  <div className="mt-2 space-y-1.5">
                    {group.options.map((opt) => {
                      const active = picked.includes(opt.id);
                      return (
                        <button
                          key={opt.id}
                          type="button"
                          onClick={() => toggleOption(group, opt.id)}
                          className={`flex w-full items-center justify-between rounded-xl border px-3 py-2 text-sm ${
                            active
                              ? 'border-amber-600 bg-amber-50 text-amber-900'
                              : 'border-stone-200 bg-white text-stone-800'
                          }`}
                        >
                          <span>{opt.name}</span>
                          <span className="text-xs font-medium text-stone-500">
                            {opt.price_delta_minor > 0
                              ? `+${formatMoneyMinor(opt.price_delta_minor, detail.currency)}`
                              : 'Included'}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              );
            })}
          </div>

          <div className="mt-4">
            <label htmlFor="item-note" className="block text-xs font-medium text-stone-600">
              Special instructions (optional)
            </label>
            <input
              id="item-note"
              type="text"
              maxLength={300}
              placeholder="e.g. Less spicy, no onions"
              value={itemNote}
              onChange={(e) => setItemNote(e.target.value)}
              className="mt-1 block w-full rounded-xl border border-stone-300 px-3 py-2 text-sm"
            />
          </div>

          <div className="mt-4 flex items-center justify-between border-t border-stone-200 pt-3">
            <div>
              <p className="text-xs text-stone-500">Estimated total</p>
              <p className="text-lg font-bold text-stone-900">
                {formatMoneyMinor(estimateMinor, detail.currency)}
              </p>
            </div>
            <Button disabled={missingRequired} onClick={handleAddToCart}>
              {missingRequired ? 'Select required options' : 'Add to cart'}
            </Button>
          </div>
        </Card>
      )}

      {visibleCategories.map((cat) => (
        <Card key={cat.id}>
          <h2 className="text-base font-bold text-stone-900">{cat.name}</h2>
          {cat.items.length === 0 ? (
            <p className="mt-2 text-sm text-stone-500">No items available right now.</p>
          ) : (
            <ul className="mt-3 divide-y divide-stone-100">
              {cat.items.map((item) => (
                <li
                  key={item.id}
                  className="flex items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
                >
                  <div>
                    <p className="text-sm font-semibold text-stone-900">{item.name}</p>
                    {item.description && (
                      <p className="text-xs text-stone-500">{item.description}</p>
                    )}
                    <p className="mt-1 text-sm font-medium text-stone-800">
                      {formatMoneyMinor(item.price_minor, item.currency)}
                    </p>
                  </div>
                  <Button
                    variant="secondary"
                    className="px-3 py-1.5 text-xs"
                    onClick={() => void openItem(item.id)}
                  >
                    Customize
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </Card>
      ))}

      {itemCount > 0 && (
        <div className="sticky bottom-4">
          <Link
            to="/cart"
            className="flex items-center justify-between rounded-2xl bg-amber-600 px-5 py-3.5 text-sm font-semibold text-white shadow-lg hover:bg-amber-700"
          >
            <span>
              View Cart ({itemCount} {itemCount === 1 ? 'item' : 'items'})
            </span>
            <span>{formatMoneyMinor(estimatedSubtotalMinor, currency)} est.</span>
          </Link>
        </div>
      )}
    </div>
  );
}
