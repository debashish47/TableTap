import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { StatusBadge } from '../components/ui/StatusBadge';
import {
  ApiError,
  adminCreateCategory,
  adminCreateCustomizationGroup,
  adminCreateCustomizationOption,
  adminCreateMenuItem,
  adminListCategories,
  adminListMenuItems,
  adminToggleItemAvailability,
  adminUpdateCategory,
  type MenuCategory,
  type MenuItem,
} from '../lib/api';
import { useAuth } from '../lib/auth';
import { formatMoneyMinor, parseMajorToMinor } from '../lib/money';

export function AdminMenuPage() {
  const { csrfToken } = useAuth();
  const [categories, setCategories] = useState<MenuCategory[]>([]);
  const [items, setItems] = useState<MenuItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [catName, setCatName] = useState('');
  const [itemCatId, setItemCatId] = useState('');
  const [itemName, setItemName] = useState('');
  const [itemDesc, setItemDesc] = useState('');
  const [itemPrice, setItemPrice] = useState('');

  const [groupItemId, setGroupItemId] = useState('');
  const [groupName, setGroupName] = useState('');
  const [groupType, setGroupType] = useState<'SINGLE' | 'MULTIPLE'>('SINGLE');
  const [groupRequired, setGroupRequired] = useState(true);
  const [groupMax, setGroupMax] = useState('1');
  const [lastGroupId, setLastGroupId] = useState('');

  const [optName, setOptName] = useState('');
  const [optDelta, setOptDelta] = useState('0');

  const loadAll = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      setError(null);
      try {
        const [cats, its] = await Promise.all([
          adminListCategories(signal),
          adminListMenuItems(signal),
        ]);
        setCategories(cats);
        setItems(its);
        if (cats.length > 0 && !itemCatId) {
          setItemCatId(cats[0].id);
        }
        if (its.length > 0 && !groupItemId) {
          setGroupItemId(its[0].id);
        }
      } catch (err) {
        if (!signal?.aborted) {
          setError(err instanceof Error ? err.message : 'Unable to load menu.');
        }
      } finally {
        if (!signal?.aborted) {
          setLoading(false);
        }
      }
    },
    [itemCatId, groupItemId],
  );

  useEffect(() => {
    const controller = new AbortController();
    void loadAll(controller.signal);
    return () => controller.abort();
  }, [loadAll]);

  async function handleAddCategory(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setNotice(null);
    try {
      const cat = await adminCreateCategory(
        { name: catName.trim(), display_order: categories.length + 1 },
        csrfToken,
      );
      setCategories((prev) => [...prev, cat]);
      if (!itemCatId) {
        setItemCatId(cat.id);
      }
      setCatName('');
      setNotice(`Added category "${cat.name}".`);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? (err.details[0]?.message ?? err.message)
          : 'Failed to create category.',
      );
    }
  }

  async function handleToggleCategory(cat: MenuCategory) {
    setError(null);
    try {
      const updated = await adminUpdateCategory(cat.id, { is_active: !cat.is_active }, csrfToken);
      setCategories((prev) => prev.map((c) => (c.id === updated.id ? updated : c)));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update category.');
    }
  }

  async function handleAddItem(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setNotice(null);
    const priceMinor = parseMajorToMinor(itemPrice);
    if (priceMinor === null) {
      setError('Enter a valid price (e.g. 180 or 180.50).');
      return;
    }
    try {
      const created = await adminCreateMenuItem(
        {
          category_id: itemCatId,
          name: itemName.trim(),
          description: itemDesc.trim(),
          price_minor: priceMinor,
          display_order: items.length + 1,
        },
        csrfToken,
      );
      setItems((prev) => [...prev, created]);
      if (!groupItemId) {
        setGroupItemId(created.id);
      }
      setItemName('');
      setItemDesc('');
      setItemPrice('');
      setNotice(`Added menu item "${created.name}".`);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? (err.details[0]?.message ?? err.message)
          : 'Failed to create item.',
      );
    }
  }

  async function handleToggleItem(item: MenuItem) {
    setError(null);
    try {
      const updated = await adminToggleItemAvailability(item.id, !item.is_available, csrfToken);
      setItems((prev) => prev.map((i) => (i.id === updated.id ? updated : i)));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to toggle availability.');
    }
  }

  async function handleAddGroup(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setNotice(null);
    const maxSelect = groupType === 'SINGLE' ? 1 : Math.max(1, Number.parseInt(groupMax, 10) || 1);
    const minSelect = groupRequired ? 1 : 0;
    try {
      const g = await adminCreateCustomizationGroup(
        groupItemId,
        {
          name: groupName.trim(),
          selection_type: groupType,
          min_select: minSelect,
          max_select: maxSelect,
          required: groupRequired,
          display_order: 1,
        },
        csrfToken,
      );
      setLastGroupId(g.id);
      setGroupName('');
      setNotice(`Added customization group "${g.name}". You can now add options below.`);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? (err.details[0]?.message ?? err.message)
          : 'Failed to create group.',
      );
    }
  }

  async function handleAddOption(e: FormEvent) {
    e.preventDefault();
    if (!lastGroupId) {
      return;
    }
    setError(null);
    setNotice(null);
    const deltaMinor = parseMajorToMinor(optDelta);
    if (deltaMinor === null) {
      setError('Enter a valid option price delta (e.g. 0 or 50.00).');
      return;
    }
    try {
      const o = await adminCreateCustomizationOption(
        lastGroupId,
        {
          name: optName.trim(),
          price_delta_minor: deltaMinor,
          is_available: true,
          display_order: 1,
        },
        csrfToken,
      );
      setOptName('');
      setOptDelta('0');
      setNotice(`Added option "${o.name}" (+${formatMoneyMinor(o.price_delta_minor)}).`);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? (err.details[0]?.message ?? err.message)
          : 'Failed to create option.',
      );
    }
  }

  return (
    <div className="space-y-5">
      {error && (
        <div
          role="alert"
          className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800"
        >
          {error}
        </div>
      )}
      {notice && (
        <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">
          {notice}
        </div>
      )}

      <Card>
        <h1 className="text-lg font-bold text-stone-900">Menu Categories</h1>
        <form className="mt-3 flex gap-2" onSubmit={(e) => void handleAddCategory(e)}>
          <input
            type="text"
            required
            placeholder="Category name (e.g. Burgers)"
            value={catName}
            onChange={(e) => setCatName(e.target.value)}
            className="flex-1 rounded-xl border border-stone-300 px-3 py-2 text-sm focus:border-amber-600 focus:outline-none"
          />
          <Button type="submit">Add</Button>
        </form>
        {loading ? (
          <p className="mt-3 text-sm text-stone-500">Loading…</p>
        ) : (
          <ul className="mt-3 divide-y divide-stone-100">
            {categories.map((cat) => (
              <li key={cat.id} className="flex items-center justify-between py-2">
                <div className="flex items-center gap-2">
                  <span className="text-sm font-medium text-stone-900">{cat.name}</span>
                  <StatusBadge
                    label={cat.is_active ? 'Active' : 'Hidden'}
                    tone={cat.is_active ? 'success' : 'neutral'}
                  />
                </div>
                <Button
                  variant="secondary"
                  className="px-3 py-1 text-xs"
                  onClick={() => void handleToggleCategory(cat)}
                >
                  {cat.is_active ? 'Hide' : 'Show'}
                </Button>
              </li>
            ))}
          </ul>
        )}
      </Card>

      <Card>
        <h2 className="text-lg font-bold text-stone-900">Menu Items</h2>
        <form
          className="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2"
          onSubmit={(e) => void handleAddItem(e)}
        >
          <select
            aria-label="Category"
            value={itemCatId}
            onChange={(e) => setItemCatId(e.target.value)}
            required
            className="rounded-xl border border-stone-300 bg-white px-3 py-2 text-sm"
          >
            <option value="">Select category</option>
            {categories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
          <input
            type="text"
            required
            placeholder="Item name"
            value={itemName}
            onChange={(e) => setItemName(e.target.value)}
            className="rounded-xl border border-stone-300 px-3 py-2 text-sm"
          />
          <input
            type="text"
            placeholder="Description (optional)"
            value={itemDesc}
            onChange={(e) => setItemDesc(e.target.value)}
            className="rounded-xl border border-stone-300 px-3 py-2 text-sm"
          />
          <input
            type="text"
            required
            inputMode="decimal"
            placeholder="Price (e.g. 180.00)"
            value={itemPrice}
            onChange={(e) => setItemPrice(e.target.value)}
            className="rounded-xl border border-stone-300 px-3 py-2 text-sm"
          />
          <div className="sm:col-span-2">
            <Button type="submit" disabled={categories.length === 0}>
              Add Menu Item
            </Button>
          </div>
        </form>

        <ul className="mt-4 divide-y divide-stone-100">
          {items.map((item) => (
            <li key={item.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
              <div>
                <div className="flex items-center gap-2">
                  <span className="text-sm font-semibold text-stone-900">{item.name}</span>
                  <StatusBadge
                    label={item.is_available ? 'Available' : 'Unavailable'}
                    tone={item.is_available ? 'success' : 'danger'}
                  />
                </div>
                <p className="text-xs text-stone-500">
                  {formatMoneyMinor(item.price_minor, item.currency)}
                </p>
              </div>
              <Button
                variant="secondary"
                className="px-3 py-1 text-xs"
                onClick={() => void handleToggleItem(item)}
              >
                {item.is_available ? 'Mark unavailable' : 'Mark available'}
              </Button>
            </li>
          ))}
        </ul>
      </Card>

      <Card>
        <h2 className="text-lg font-bold text-stone-900">Customization Groups &amp; Options</h2>
        <form
          className="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2"
          onSubmit={(e) => void handleAddGroup(e)}
        >
          <select
            aria-label="Menu item"
            value={groupItemId}
            onChange={(e) => setGroupItemId(e.target.value)}
            required
            className="rounded-xl border border-stone-300 bg-white px-3 py-2 text-sm"
          >
            <option value="">Select item</option>
            {items.map((it) => (
              <option key={it.id} value={it.id}>
                {it.name}
              </option>
            ))}
          </select>
          <input
            type="text"
            required
            placeholder="Group name (e.g. Size)"
            value={groupName}
            onChange={(e) => setGroupName(e.target.value)}
            className="rounded-xl border border-stone-300 px-3 py-2 text-sm"
          />
          <select
            value={groupType}
            onChange={(e) => setGroupType(e.target.value as 'SINGLE' | 'MULTIPLE')}
            className="rounded-xl border border-stone-300 bg-white px-3 py-2 text-sm"
          >
            <option value="SINGLE">Single choice</option>
            <option value="MULTIPLE">Multiple choice</option>
          </select>
          {groupType === 'MULTIPLE' ? (
            <input
              type="number"
              min={1}
              value={groupMax}
              onChange={(e) => setGroupMax(e.target.value)}
              placeholder="Max selections"
              className="rounded-xl border border-stone-300 px-3 py-2 text-sm"
            />
          ) : (
            <label className="flex items-center gap-2 text-sm text-stone-700">
              <input
                type="checkbox"
                checked={groupRequired}
                onChange={(e) => setGroupRequired(e.target.checked)}
              />
              Required selection
            </label>
          )}
          <div className="sm:col-span-2">
            <Button type="submit" disabled={items.length === 0}>
              Create Group
            </Button>
          </div>
        </form>

        {lastGroupId && (
          <form
            className="mt-4 flex flex-wrap gap-2 border-t border-stone-100 pt-4"
            onSubmit={(e) => void handleAddOption(e)}
          >
            <input
              type="text"
              required
              placeholder="Option name (e.g. Large)"
              value={optName}
              onChange={(e) => setOptName(e.target.value)}
              className="flex-1 rounded-xl border border-stone-300 px-3 py-2 text-sm"
            />
            <input
              type="text"
              required
              inputMode="decimal"
              placeholder="Extra price (0)"
              value={optDelta}
              onChange={(e) => setOptDelta(e.target.value)}
              className="w-32 rounded-xl border border-stone-300 px-3 py-2 text-sm"
            />
            <Button type="submit" variant="secondary">
              Add Option
            </Button>
          </form>
        )}
      </Card>
    </div>
  );
}
