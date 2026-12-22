import { Head, setLayoutProps, useForm, usePage } from '@inertiajs/react';
import {
    AlertTriangle,
    ArrowDownRight,
    ArrowUpRight,
    Edit,
    Package,
    Plus,
    Warehouse,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import {
    CurrencyDisplay,
    DataTable,
    DateDisplay,
    EmptyState,
    InputError,
    MetricCard,
    PageHero,
    SlideOverForm,
    StatusBadge,
} from '@/components/common';
import type { DataTableColumn } from '@/components/common';
import {
    nativeSelectClass,
    nativeTextareaClass,
    todayIso,
} from '@/components/farmops/formStyles';
import type {
    InventoryItemRow,
    InventoryMovementRow,
} from '@/components/farmops/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { formatCurrency } from '@/lib/currency';
import { routes } from '@/routes';
import type { FarmOperationPermissions, FarmOption } from '@/types';

type InventoryProps = {
    permissions: FarmOperationPermissions;
    currency: string;
    summary: {
        totalItems: number;
        lowStockCount: number;
        totalStockValue: string;
        recentUsageCost: string;
    };
    items: InventoryItemRow[];
    movements: InventoryMovementRow[];
    farms: Array<{
        id: number;
        name: string;
        productionCycles: Array<{ id: number; name: string }>;
    }>;
    options: {
        categories: FarmOption[];
        movementTypes: FarmOption[];
    };
};

export default function InventoryIndex({
    permissions,
    currency,
    summary,
    items,
    movements,
    farms,
    options,
}: InventoryProps) {
    const { currentTeam } = usePage().props;
    const teamSlug = currentTeam?.slug ?? '';

    const [itemModalOpen, setItemModalOpen] = useState(false);
    const [editingItem, setEditingItem] = useState<InventoryItemRow | null>(
        null,
    );
    const [movementItem, setMovementItem] = useState<InventoryItemRow | null>(
        null,
    );
    const [categoryFilter, setCategoryFilter] = useState('all');
    const [lowStockOnly, setLowStockOnly] = useState(false);

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: teamSlug ? routes.dashboard(teamSlug) : '/',
                },
                {
                    title: 'Stock & Feed',
                    href: teamSlug ? routes.inventory.index(teamSlug) : '/',
                },
            ],
        });
    }, [teamSlug]);

    const itemForm = useForm({
        farm_id: '',
        name: '',
        category: options.categories[0]?.value ?? 'feed',
        sku: '',
        unit: 'bags',
        unit_weight_kg: '',
        current_quantity: '0',
        reorder_level: '0',
        unit_cost: '',
        supplier_name: '',
        notes: '',
        is_active: true,
    });

    const movementForm = useForm({
        movement_type: 'purchase',
        adjustment_direction: 'in',
        quantity: '',
        unit_cost: '',
        movement_date: todayIso(),
        farm_id: '',
        production_cycle_id: '',
        reference: '',
        notes: '',
        record_as_expense: true,
    });

    const filteredItems = useMemo(
        () =>
            items.filter((item) => {
                if (
                    categoryFilter !== 'all' &&
                    item.category !== categoryFilter
                ) {
                    return false;
                }

                if (lowStockOnly && !item.isLowStock) {
                    return false;
                }

                return true;
            }),
        [items, categoryFilter, lowStockOnly],
    );

    const selectedMoveFarm = useMemo(
        () => farms.find((f) => String(f.id) === movementForm.data.farm_id),
        [farms, movementForm.data.farm_id],
    );

    const openCreateItem = () => {
        setEditingItem(null);
        itemForm.setData({
            farm_id: '',
            name: '',
            category: options.categories[0]?.value ?? 'feed',
            sku: '',
            unit: 'bags',
            unit_weight_kg: '',
            current_quantity: '0',
            reorder_level: '0',
            unit_cost: '',
            supplier_name: '',
            notes: '',
            is_active: true,
        });
        setItemModalOpen(true);
    };

    const openEditItem = (item: InventoryItemRow) => {
        setEditingItem(item);
        itemForm.setData({
            farm_id: item.farmId ? String(item.farmId) : '',
            name: item.name,
            category: item.category,
            sku: item.sku ?? '',
            unit: item.unit,
            unit_weight_kg: item.unitWeightKg ?? '',
            current_quantity: item.currentQuantity,
            reorder_level: item.reorderLevel,
            unit_cost: item.unitCost,
            supplier_name: item.supplierName ?? '',
            notes: item.notes ?? '',
            is_active: item.isActive ?? true,
        });
        setItemModalOpen(true);
    };

    const openMovementModal = (item: InventoryItemRow) => {
        setMovementItem(item);
        movementForm.setData({
            movement_type: permissions.canManageFarmOperations
                ? 'purchase'
                : 'usage',
            adjustment_direction: 'in',
            quantity: '',
            unit_cost: item.unitCost || '',
            movement_date: todayIso(),
            farm_id: item.farmId ? String(item.farmId) : '',
            production_cycle_id: '',
            reference: '',
            notes: '',
            record_as_expense: true,
        });
    };

    const submitItem = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!teamSlug) {
            return;
        }

        itemForm.transform((data) => ({
            ...data,
            farm_id: data.farm_id ? Number(data.farm_id) : null,
            sku: data.sku || null,
            unit_weight_kg: data.unit_weight_kg || null,
            unit_cost: data.unit_cost || null,
            supplier_name: data.supplier_name || null,
            notes: data.notes || null,
        }));

        if (editingItem) {
            itemForm.patch(routes.inventory.update(teamSlug, editingItem.id), {
                preserveScroll: true,
                onSuccess: () => setItemModalOpen(false),
            });
        } else {
            itemForm.post(routes.inventory.store(teamSlug), {
                preserveScroll: true,
                onSuccess: () => {
                    itemForm.reset();
                    setItemModalOpen(false);
                },
            });
        }
    };

    const submitMovement = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!movementItem || !teamSlug) {
            return;
        }

        movementForm.transform((data) => ({
            ...data,
            adjustment_direction:
                data.movement_type === 'adjustment'
                    ? data.adjustment_direction
                    : null,
            unit_cost: data.unit_cost || null,
            farm_id: data.farm_id ? Number(data.farm_id) : null,
            production_cycle_id: data.production_cycle_id
                ? Number(data.production_cycle_id)
                : null,
            reference: data.reference || null,
            notes: data.notes || null,
            record_as_expense:
                data.movement_type === 'purchase'
                    ? data.record_as_expense
                    : false,
        }));

        movementForm.post(
            routes.inventory.movementsStore(teamSlug, movementItem.id),
            {
                preserveScroll: true,
                onSuccess: () => {
                    movementForm.reset();
                    setMovementItem(null);
                },
            },
        );
    };

    const columns: DataTableColumn<InventoryItemRow>[] = [
        {
            key: 'name',
            header: 'Item',
            cell: (item) => (
                <div>
                    <div className="flex flex-wrap items-center gap-2">
                        <span className="font-semibold">{item.name}</span>
                        {item.isLowStock && (
                            <StatusBadge label="Low stock" tone="warning" />
                        )}
                        {item.isActive === false && (
                            <StatusBadge label="Inactive" tone="secondary" />
                        )}
                    </div>
                    <p className="text-xs text-muted-foreground">
                        {item.categoryLabel}
                        {item.farmName ? ` · ${item.farmName}` : ' · Shared'}
                        {item.sku ? ` · SKU ${item.sku}` : ''}
                    </p>
                </div>
            ),
        },
        {
            key: 'qty',
            header: 'On hand',
            align: 'right',
            cell: (item) => (
                <div className="tabular-nums">
                    <span className="font-semibold">
                        {item.currentQuantity} {item.unit}
                    </span>
                    <p className="text-xs text-muted-foreground">
                        Min {item.reorderLevel}
                    </p>
                </div>
            ),
        },
        {
            key: 'cost',
            header: 'Unit cost',
            align: 'right',
            cell: (item) => (
                <CurrencyDisplay
                    amount={item.unitCost}
                    currency={item.currency}
                />
            ),
        },
        {
            key: 'value',
            header: 'Stock value',
            align: 'right',
            cell: (item) => (
                <CurrencyDisplay
                    amount={item.stockValue ?? '0.00'}
                    currency={item.currency}
                    className="font-semibold"
                />
            ),
        },
        {
            key: 'actions',
            header: '',
            align: 'right',
            cell: (item) => (
                <div className="flex justify-end gap-1.5">
                    {permissions.canManageFieldWork && (
                        <Button
                            type="button"
                            size="sm"
                            variant="outline"
                            onClick={() => openMovementModal(item)}
                        >
                            Move stock
                        </Button>
                    )}
                    {permissions.canManageFarmOperations && (
                        <Button
                            type="button"
                            size="icon-sm"
                            variant="ghost"
                            aria-label={`Edit ${item.name}`}
                            onClick={() => openEditItem(item)}
                        >
                            <Edit className="size-4" />
                        </Button>
                    )}
                </div>
            ),
        },
    ];

    const availableMovementTypes = useMemo(
        () =>
            permissions.canManageFarmOperations
                ? options.movementTypes
                : options.movementTypes.filter((t) => t.value === 'usage'),
        [options.movementTypes, permissions.canManageFarmOperations],
    );

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Stock & Feed Inventory" />

            <PageHero
                eyebrow="Supply Chain"
                title="Stock & Feed Inventory"
                description="Track feed bags, medication, seeds, fertilizers, reorder thresholds, and purchase expenses."
                actions={
                    permissions.canManageFarmOperations && (
                        <Button
                            type="button"
                            className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                            onClick={openCreateItem}
                        >
                            <Plus className="mr-1.5 size-4" />
                            Add stock item
                        </Button>
                    )
                }
            />

            <div className="grid grid-cols-2 gap-3 xl:grid-cols-4">
                <MetricCard
                    label="Active items"
                    value={summary.totalItems}
                    icon={Package}
                />
                <MetricCard
                    label="Low stock alerts"
                    value={summary.lowStockCount}
                    icon={AlertTriangle}
                    tone={summary.lowStockCount > 0 ? 'amber' : 'default'}
                />
                <MetricCard
                    label="Stock value"
                    value={formatCurrency(summary.totalStockValue, currency)}
                    icon={Warehouse}
                    tone="emerald"
                />
                <MetricCard
                    label="30-day usage cost"
                    value={formatCurrency(summary.recentUsageCost, currency)}
                    icon={ArrowDownRight}
                    tone="cyan"
                />
            </div>

            {/* Filters */}
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border bg-card p-4">
                <div className="flex flex-wrap gap-1.5">
                    {[
                        { value: 'all', label: 'All' },
                        ...options.categories,
                    ].map((cat) => (
                        <button
                            key={cat.value}
                            type="button"
                            onClick={() => setCategoryFilter(cat.value)}
                            className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                                categoryFilter === cat.value
                                    ? 'border-primary bg-primary text-primary-foreground'
                                    : 'bg-background text-muted-foreground hover:bg-accent'
                            }`}
                        >
                            {cat.label}
                        </button>
                    ))}
                </div>
                <label className="flex items-center gap-2 text-xs font-medium">
                    <input
                        type="checkbox"
                        checked={lowStockOnly}
                        onChange={(e) => setLowStockOnly(e.target.checked)}
                        className="size-4 accent-primary"
                    />
                    Low stock only
                </label>
            </div>

            <DataTable
                rows={filteredItems}
                columns={columns}
                getRowKey={(row) => row.id}
                caption="Inventory items"
                emptyState={
                    <EmptyState
                        title="No inventory items found"
                        description="Add feed, drugs, seeds, or fertilizer to track stock levels and link usage directly to cycles."
                        icon={Package}
                    />
                }
            />

            {/* Recent Movements */}
            <section className="space-y-3 rounded-2xl border bg-card p-5">
                <h2 className="text-base font-semibold">Recent movements</h2>
                {movements.length === 0 ? (
                    <p className="text-sm text-muted-foreground">
                        No stock movements recorded yet.
                    </p>
                ) : (
                    <div className="divide-y">
                        {movements.map((move) => (
                            <div
                                key={move.id}
                                className="flex flex-wrap items-center justify-between gap-3 py-3 text-sm"
                            >
                                <div className="flex items-center gap-3">
                                    <span
                                        className={`flex size-8 items-center justify-center rounded-lg ${
                                            move.isDeduction
                                                ? 'bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300'
                                                : 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300'
                                        }`}
                                    >
                                        {move.isDeduction ? (
                                            <ArrowDownRight className="size-4" />
                                        ) : (
                                            <ArrowUpRight className="size-4" />
                                        )}
                                    </span>
                                    <div>
                                        <p className="font-medium">
                                            {move.itemName ?? 'Item'}{' '}
                                            <Badge
                                                variant="outline"
                                                className="ml-1 text-xs"
                                            >
                                                {move.movementTypeLabel}
                                            </Badge>
                                        </p>
                                        <p className="text-xs text-muted-foreground">
                                            <DateDisplay
                                                value={move.movementDate}
                                            />
                                            {move.farmName
                                                ? ` · ${move.farmName}`
                                                : ''}
                                            {move.productionCycleName
                                                ? ` / ${move.productionCycleName}`
                                                : ''}
                                            {move.recordedBy
                                                ? ` · by ${move.recordedBy}`
                                                : ''}
                                        </p>
                                    </div>
                                </div>
                                <div className="text-right tabular-nums">
                                    <p className="font-semibold">
                                        {move.isDeduction ? '-' : '+'}
                                        {move.quantity} {move.itemUnit ?? ''}
                                    </p>
                                    <p className="text-xs text-muted-foreground">
                                        <CurrencyDisplay
                                            amount={move.totalCost}
                                            currency={move.currency}
                                        />
                                    </p>
                                </div>
                            </div>
                        ))}
                    </div>
                )}
            </section>

            {/* Add / Edit Item Slide-Over */}
            <SlideOverForm
                open={itemModalOpen}
                onOpenChange={setItemModalOpen}
                title={
                    editingItem ? 'Edit inventory item' : 'Add inventory item'
                }
                wide
            >
                <form
                    onSubmit={submitItem}
                    className="grid gap-4 sm:grid-cols-2"
                >
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="inv-name">Item name</Label>
                        <Input
                            id="inv-name"
                            value={itemForm.data.name}
                            onChange={(e) =>
                                itemForm.setData('name', e.target.value)
                            }
                            placeholder="e.g. Broiler Starter Mash (25kg)"
                            required
                        />
                        <InputError message={itemForm.errors.name} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="inv-category">Category</Label>
                        <select
                            id="inv-category"
                            value={itemForm.data.category}
                            onChange={(e) =>
                                itemForm.setData('category', e.target.value)
                            }
                            className={nativeSelectClass}
                        >
                            {options.categories.map((cat) => (
                                <option key={cat.value} value={cat.value}>
                                    {cat.label}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="inv-farm">Farm scope</Label>
                        <select
                            id="inv-farm"
                            value={itemForm.data.farm_id}
                            onChange={(e) =>
                                itemForm.setData('farm_id', e.target.value)
                            }
                            className={nativeSelectClass}
                        >
                            <option value="">Shared across all farms</option>
                            {farms.map((farm) => (
                                <option key={farm.id} value={String(farm.id)}>
                                    {farm.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="inv-unit">Unit</Label>
                        <Input
                            id="inv-unit"
                            value={itemForm.data.unit}
                            onChange={(e) =>
                                itemForm.setData('unit', e.target.value)
                            }
                            placeholder="bags, kg, bottles, L"
                            required
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="inv-sku">SKU (optional)</Label>
                        <Input
                            id="inv-sku"
                            value={itemForm.data.sku}
                            onChange={(e) =>
                                itemForm.setData('sku', e.target.value)
                            }
                        />
                    </div>
                    {!editingItem && (
                        <div className="grid gap-1.5">
                            <Label htmlFor="inv-qty">Opening quantity</Label>
                            <Input
                                id="inv-qty"
                                type="number"
                                step="0.01"
                                min="0"
                                value={itemForm.data.current_quantity}
                                onChange={(e) =>
                                    itemForm.setData(
                                        'current_quantity',
                                        e.target.value,
                                    )
                                }
                            />
                        </div>
                    )}
                    <div className="grid gap-1.5">
                        <Label htmlFor="inv-reorder">Reorder level</Label>
                        <Input
                            id="inv-reorder"
                            type="number"
                            step="0.01"
                            min="0"
                            value={itemForm.data.reorder_level}
                            onChange={(e) =>
                                itemForm.setData(
                                    'reorder_level',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="inv-cost">Unit cost ({currency})</Label>
                        <Input
                            id="inv-cost"
                            type="number"
                            step="0.01"
                            min="0"
                            value={itemForm.data.unit_cost}
                            onChange={(e) =>
                                itemForm.setData('unit_cost', e.target.value)
                            }
                        />
                        <InputError message={itemForm.errors.unit_cost} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="inv-weight">
                            Weight per unit (kg, optional)
                        </Label>
                        <Input
                            id="inv-weight"
                            type="number"
                            step="0.01"
                            min="0.01"
                            value={itemForm.data.unit_weight_kg}
                            onChange={(e) =>
                                itemForm.setData(
                                    'unit_weight_kg',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="inv-supplier">Supplier</Label>
                        <Input
                            id="inv-supplier"
                            value={itemForm.data.supplier_name}
                            onChange={(e) =>
                                itemForm.setData(
                                    'supplier_name',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="inv-notes">Notes</Label>
                        <textarea
                            id="inv-notes"
                            rows={2}
                            value={itemForm.data.notes}
                            onChange={(e) =>
                                itemForm.setData('notes', e.target.value)
                            }
                            className={nativeTextareaClass}
                        />
                    </div>
                    {editingItem && (
                        <label className="flex items-center gap-2 text-sm sm:col-span-2">
                            <input
                                type="checkbox"
                                checked={itemForm.data.is_active}
                                onChange={(e) =>
                                    itemForm.setData(
                                        'is_active',
                                        e.target.checked,
                                    )
                                }
                                className="size-4 accent-primary"
                            />
                            Item is active
                        </label>
                    )}
                    <div className="sm:col-span-2">
                        <Button type="submit" disabled={itemForm.processing}>
                            {editingItem ? 'Save changes' : 'Create item'}
                        </Button>
                    </div>
                </form>
            </SlideOverForm>

            {/* Record Movement Slide-Over */}
            <SlideOverForm
                open={movementItem !== null}
                onOpenChange={(open) => {
                    if (!open) {
                        setMovementItem(null);
                    }
                }}
                title={`Record stock movement`}
                description={
                    movementItem
                        ? `${movementItem.name} (${movementItem.currentQuantity} ${movementItem.unit} on hand)`
                        : undefined
                }
            >
                <form onSubmit={submitMovement} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="move-type">Movement type</Label>
                        <select
                            id="move-type"
                            value={movementForm.data.movement_type}
                            onChange={(e) =>
                                movementForm.setData(
                                    'movement_type',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            {availableMovementTypes.map((opt) => (
                                <option key={opt.value} value={opt.value}>
                                    {opt.label}
                                </option>
                            ))}
                        </select>
                        <InputError
                            message={movementForm.errors.movement_type}
                        />
                    </div>
                    {movementForm.data.movement_type === 'adjustment' && (
                        <div className="grid gap-1.5">
                            <Label htmlFor="move-dir">
                                Adjustment direction
                            </Label>
                            <select
                                id="move-dir"
                                value={movementForm.data.adjustment_direction}
                                onChange={(e) =>
                                    movementForm.setData(
                                        'adjustment_direction',
                                        e.target.value,
                                    )
                                }
                                className={nativeSelectClass}
                            >
                                <option value="in">Stock in (+)</option>
                                <option value="out">Stock out (-)</option>
                            </select>
                        </div>
                    )}
                    <div className="grid grid-cols-2 gap-3">
                        <div className="grid gap-1.5">
                            <Label htmlFor="move-qty">Quantity</Label>
                            <Input
                                id="move-qty"
                                type="number"
                                step="0.01"
                                min="0.01"
                                value={movementForm.data.quantity}
                                onChange={(e) =>
                                    movementForm.setData(
                                        'quantity',
                                        e.target.value,
                                    )
                                }
                                required
                            />
                            <InputError
                                message={movementForm.errors.quantity}
                            />
                        </div>
                        <div className="grid gap-1.5">
                            <Label htmlFor="move-date">Date</Label>
                            <Input
                                id="move-date"
                                type="date"
                                value={movementForm.data.movement_date}
                                onChange={(e) =>
                                    movementForm.setData(
                                        'movement_date',
                                        e.target.value,
                                    )
                                }
                                required
                            />
                        </div>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="move-cost">
                            Unit cost ({currency}, optional)
                        </Label>
                        <Input
                            id="move-cost"
                            type="number"
                            step="0.01"
                            min="0"
                            value={movementForm.data.unit_cost}
                            onChange={(e) =>
                                movementForm.setData(
                                    'unit_cost',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="move-farm">Farm (optional)</Label>
                        <select
                            id="move-farm"
                            value={movementForm.data.farm_id}
                            onChange={(e) =>
                                movementForm.setData((prev) => ({
                                    ...prev,
                                    farm_id: e.target.value,
                                    production_cycle_id: '',
                                }))
                            }
                            className={nativeSelectClass}
                        >
                            <option value="">General</option>
                            {farms.map((farm) => (
                                <option key={farm.id} value={String(farm.id)}>
                                    {farm.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    {selectedMoveFarm &&
                        selectedMoveFarm.productionCycles.length > 0 && (
                            <div className="grid gap-1.5">
                                <Label htmlFor="move-cycle">
                                    Cycle (optional)
                                </Label>
                                <select
                                    id="move-cycle"
                                    value={
                                        movementForm.data.production_cycle_id
                                    }
                                    onChange={(e) =>
                                        movementForm.setData(
                                            'production_cycle_id',
                                            e.target.value,
                                        )
                                    }
                                    className={nativeSelectClass}
                                >
                                    <option value="">None</option>
                                    {selectedMoveFarm.productionCycles.map(
                                        (c) => (
                                            <option
                                                key={c.id}
                                                value={String(c.id)}
                                            >
                                                {c.name}
                                            </option>
                                        ),
                                    )}
                                </select>
                            </div>
                        )}
                    {movementForm.data.movement_type === 'purchase' && (
                        <label className="flex items-start gap-2.5 rounded-xl border bg-muted/40 p-3 text-sm">
                            <input
                                type="checkbox"
                                checked={movementForm.data.record_as_expense}
                                onChange={(e) =>
                                    movementForm.setData(
                                        'record_as_expense',
                                        e.target.checked,
                                    )
                                }
                                className="mt-0.5 size-4 accent-primary"
                            />
                            <span>
                                <strong className="block font-medium">
                                    Record purchase as finance expense
                                </strong>
                                <span className="text-xs text-muted-foreground">
                                    Automatically creates a matching expense
                                    entry.
                                </span>
                            </span>
                        </label>
                    )}
                    <div className="grid gap-1.5">
                        <Label htmlFor="move-ref">Reference (optional)</Label>
                        <Input
                            id="move-ref"
                            value={movementForm.data.reference}
                            onChange={(e) =>
                                movementForm.setData(
                                    'reference',
                                    e.target.value,
                                )
                            }
                            placeholder="Invoice or delivery note #"
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="move-notes">Notes</Label>
                        <textarea
                            id="move-notes"
                            rows={2}
                            value={movementForm.data.notes}
                            onChange={(e) =>
                                movementForm.setData('notes', e.target.value)
                            }
                            className={nativeTextareaClass}
                        />
                    </div>
                    <Button type="submit" disabled={movementForm.processing}>
                        Save movement
                    </Button>
                </form>
            </SlideOverForm>
        </div>
    );
}
