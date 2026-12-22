import {
    Head,
    Link,
    router,
    setLayoutProps,
    useForm,
    usePage,
} from '@inertiajs/react';
import {
    AlertTriangle,
    Calendar,
    ChevronLeft,
    ChevronRight,
    ListTodo,
    Plus,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import {
    DateDisplay,
    EmptyState,
    InputError,
    MetricCard,
    PageHero,
    SlideOverForm,
    StatusBadge,
} from '@/components/common';
import {
    nativeSelectClass,
    nativeTextareaClass,
    todayIso,
} from '@/components/farmops/formStyles';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { routes, withQuery } from '@/routes';
import type {
    Farm,
    FarmOperationOptions,
    FarmOperationPermissions,
    FarmTask,
} from '@/types';

type FarmTasksProps = {
    permissions: FarmOperationPermissions;
    farms: Farm[];
    tasks: {
        data: FarmTask[];
        current_page: number;
        per_page: number;
        total: number;
    };
    filters: { farm: number; status: string };
    taskCounts: { open: number; overdue: number; delayed: number };
    today: string;
    assignees: Array<{ id: number; name: string }>;
    options: Pick<FarmOperationOptions, 'taskStatuses'>;
};

const reasonStatuses = new Set(['delayed', 'cancelled', 'blocked']);

export default function FarmTasksIndex({
    permissions,
    farms,
    tasks,
    filters,
    taskCounts,
    today,
    assignees,
    options,
}: FarmTasksProps) {
    const { currentTeam, currentTeamFeatures } = usePage().props;
    const teamSlug = currentTeam?.slug ?? '';
    const investorMode = currentTeamFeatures?.investorMode === true;

    const [drawerOpen, setDrawerOpen] = useState(false);
    const [statusModalTask, setStatusModalTask] = useState<FarmTask | null>(
        null,
    );

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: teamSlug ? routes.dashboard(teamSlug) : '/',
                },
                {
                    title: 'Task Calendar',
                    href: teamSlug ? routes.farmTasks.index(teamSlug) : '/',
                },
            ],
        });
    }, [teamSlug]);

    const calendarQuery = useMemo(
        () => ({
            calendar_farm: filters.farm || undefined,
            calendar_status:
                filters.status === 'open' ? undefined : filters.status,
            calendar_page:
                tasks.current_page > 1 ? tasks.current_page : undefined,
        }),
        [filters.farm, filters.status, tasks.current_page],
    );

    const createForm = useForm({
        farm_id: farms[0]?.id ? String(farms[0].id) : '',
        production_unit_id: '',
        production_cycle_id: '',
        assigned_to_id: '',
        title: '',
        activity_type: '',
        description: '',
        planned_for: today || todayIso(),
        due_on: today || todayIso(),
        reminder_at: '',
        status: 'planned',
        status_reason: '',
        investor_visible: false,
    });

    const statusForm = useForm({
        status: 'in_progress',
        status_reason: '',
    });

    const selectedTaskFarm = useMemo(
        () => farms.find((f) => String(f.id) === createForm.data.farm_id),
        [farms, createForm.data.farm_id],
    );

    const applyFilters = (next: { farm?: number; status?: string }) => {
        if (!teamSlug) {
            return;
        }

        const farmVal = next.farm ?? filters.farm;
        const statusVal = next.status ?? filters.status;
        router.get(
            routes.farmTasks.index(teamSlug, {
                farm: farmVal > 0 ? farmVal : undefined,
                status: statusVal !== 'open' ? statusVal : undefined,
            }),
            {},
            { preserveState: true, preserveScroll: true },
        );
    };

    const submitCreate = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!teamSlug) {
            return;
        }

        createForm.transform((data) => ({
            ...data,
            production_unit_id: data.production_unit_id || null,
            production_cycle_id: data.production_cycle_id || null,
            assigned_to_id: data.assigned_to_id || null,
            reminder_at: data.reminder_at
                ? new Date(data.reminder_at).toISOString()
                : null,
            status_reason: data.status_reason || null,
        }));

        createForm.post(
            withQuery(routes.farmTasks.store(teamSlug), calendarQuery),
            {
                preserveScroll: true,
                onSuccess: () => {
                    createForm.reset();
                    setDrawerOpen(false);
                },
            },
        );
    };

    const openStatusModal = (task: FarmTask) => {
        setStatusModalTask(task);
        statusForm.setData({
            status: task.status,
            status_reason: task.statusReason ?? '',
        });
    };

    const submitStatus = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!statusModalTask || !teamSlug) {
            return;
        }

        statusForm.patch(
            withQuery(
                routes.farmTasks.updateStatus(teamSlug, statusModalTask.id),
                calendarQuery,
            ),
            {
                preserveScroll: true,
                onSuccess: () => {
                    statusForm.reset();
                    setStatusModalTask(null);
                },
            },
        );
    };

    const totalPages = Math.max(1, Math.ceil(tasks.total / tasks.per_page));
    const prevUrl =
        tasks.current_page > 1 && teamSlug
            ? routes.farmTasks.index(teamSlug, {
                  farm: filters.farm > 0 ? filters.farm : undefined,
                  status:
                      filters.status !== 'open' ? filters.status : undefined,
                  page: tasks.current_page - 1,
              })
            : null;
    const nextUrl =
        tasks.current_page < totalPages && teamSlug
            ? routes.farmTasks.index(teamSlug, {
                  farm: filters.farm > 0 ? filters.farm : undefined,
                  status:
                      filters.status !== 'open' ? filters.status : undefined,
                  page: tasks.current_page + 1,
              })
            : null;

    const statusNeedsReason = reasonStatuses.has(statusForm.data.status);
    const createNeedsReason = reasonStatuses.has(createForm.data.status);

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Task Calendar" />

            <PageHero
                eyebrow="Field Execution"
                title="Task Calendar"
                description="Schedule farm work, assign teammates, track overdue items, and log reasons when work is delayed or cancelled."
                actions={
                    permissions.canManageFieldWork &&
                    farms.length > 0 && (
                        <Button
                            type="button"
                            className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                            onClick={() => setDrawerOpen(true)}
                        >
                            <Plus className="mr-1.5 size-4" />
                            Schedule task
                        </Button>
                    )
                }
            />

            <div className="grid grid-cols-3 gap-3">
                <MetricCard
                    label="Open tasks"
                    value={taskCounts.open}
                    icon={ListTodo}
                />
                <MetricCard
                    label="Overdue"
                    value={taskCounts.overdue}
                    icon={AlertTriangle}
                    tone={taskCounts.overdue > 0 ? 'rose' : 'default'}
                />
                <MetricCard
                    label="Delayed"
                    value={taskCounts.delayed}
                    icon={Calendar}
                    tone={taskCounts.delayed > 0 ? 'amber' : 'default'}
                />
            </div>

            {/* Filters */}
            <div className="flex flex-wrap items-center gap-3 rounded-2xl border bg-card p-4">
                <select
                    aria-label="Filter by farm"
                    value={String(filters.farm)}
                    onChange={(e) =>
                        applyFilters({ farm: Number(e.target.value) })
                    }
                    className={`${nativeSelectClass} sm:w-52`}
                >
                    <option value="0">All farms</option>
                    {farms.map((farm) => (
                        <option key={farm.id} value={String(farm.id)}>
                            {farm.name}
                        </option>
                    ))}
                </select>
                <div className="flex flex-wrap gap-1.5">
                    {[
                        { value: 'open', label: 'Open' },
                        { value: 'overdue', label: 'Overdue' },
                        ...options.taskStatuses,
                    ].map((opt) => (
                        <button
                            key={opt.value}
                            type="button"
                            onClick={() => applyFilters({ status: opt.value })}
                            className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                                filters.status === opt.value
                                    ? 'border-primary bg-primary text-primary-foreground'
                                    : 'bg-background text-muted-foreground hover:bg-accent'
                            }`}
                        >
                            {opt.label}
                        </button>
                    ))}
                </div>
            </div>

            {tasks.data.length === 0 ? (
                <EmptyState
                    title="No tasks found"
                    description="Adjust the status or farm filter, or schedule a new task for your team."
                    icon={ListTodo}
                />
            ) : (
                <div className="space-y-3">
                    {tasks.data.map((task) => {
                        const isOverdue =
                            task.dueOn < today &&
                            task.status !== 'completed' &&
                            task.status !== 'cancelled';

                        return (
                            <article
                                key={task.id}
                                id={`farm-task-${task.id}`}
                                tabIndex={-1}
                                className={`flex flex-col gap-3 rounded-2xl border bg-card p-4 shadow-xs outline-none focus:ring-2 focus:ring-primary sm:flex-row sm:items-center sm:justify-between ${
                                    isOverdue
                                        ? 'border-rose-300 dark:border-rose-900'
                                        : ''
                                }`}
                            >
                                <div className="space-y-1">
                                    <div className="flex flex-wrap items-center gap-2">
                                        <h2 className="font-semibold">
                                            {task.title}
                                        </h2>
                                        <Badge variant="outline">
                                            {task.farmName}
                                        </Badge>
                                        {isOverdue && (
                                            <StatusBadge
                                                label="Overdue"
                                                tone="danger"
                                            />
                                        )}
                                    </div>
                                    <p className="text-xs text-muted-foreground">
                                        Due <DateDisplay value={task.dueOn} />
                                        {task.productionUnitName
                                            ? ` · ${task.productionUnitName}`
                                            : ''}
                                        {task.productionCycleName
                                            ? ` · ${task.productionCycleName}`
                                            : ''}
                                        {task.assignedTo
                                            ? ` · Assigned to ${task.assignedTo}`
                                            : ''}
                                    </p>
                                    {task.description && (
                                        <p className="text-xs text-muted-foreground">
                                            {task.description}
                                        </p>
                                    )}
                                    {task.statusReason && (
                                        <p className="text-xs text-amber-700 dark:text-amber-300">
                                            Reason: {task.statusReason}
                                        </p>
                                    )}
                                </div>
                                <div className="flex shrink-0 items-center gap-2">
                                    <StatusBadge
                                        label={task.statusLabel}
                                        tone={
                                            task.status === 'completed'
                                                ? 'success'
                                                : task.status === 'delayed'
                                                  ? 'warning'
                                                  : task.status === 'cancelled'
                                                    ? 'danger'
                                                    : 'info'
                                        }
                                    />
                                    {permissions.canManageFieldWork && (
                                        <Button
                                            type="button"
                                            size="sm"
                                            variant="outline"
                                            onClick={() =>
                                                openStatusModal(task)
                                            }
                                        >
                                            Update
                                        </Button>
                                    )}
                                </div>
                            </article>
                        );
                    })}
                </div>
            )}

            {totalPages > 1 && (
                <div className="flex items-center justify-between text-sm">
                    <p className="text-xs text-muted-foreground tabular-nums">
                        Page {tasks.current_page} of {totalPages} ({tasks.total}{' '}
                        tasks)
                    </p>
                    <div className="flex gap-2">
                        {prevUrl && (
                            <Button asChild size="sm" variant="outline">
                                <Link href={prevUrl} preserveScroll>
                                    <ChevronLeft className="mr-1 size-4" />
                                    Previous
                                </Link>
                            </Button>
                        )}
                        {nextUrl && (
                            <Button asChild size="sm" variant="outline">
                                <Link href={nextUrl} preserveScroll>
                                    Next
                                    <ChevronRight className="ml-1 size-4" />
                                </Link>
                            </Button>
                        )}
                    </div>
                </div>
            )}

            {/* Schedule Task Slide-Over */}
            <SlideOverForm
                open={drawerOpen}
                onOpenChange={setDrawerOpen}
                title="Schedule task"
                wide
            >
                <form
                    onSubmit={submitCreate}
                    className="grid gap-4 sm:grid-cols-2"
                >
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="task-title">Task title</Label>
                        <Input
                            id="task-title"
                            value={createForm.data.title}
                            onChange={(e) =>
                                createForm.setData('title', e.target.value)
                            }
                            required
                        />
                        <InputError message={createForm.errors.title} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="task-farm">Farm</Label>
                        <select
                            id="task-farm"
                            value={createForm.data.farm_id}
                            onChange={(e) =>
                                createForm.setData((prev) => ({
                                    ...prev,
                                    farm_id: e.target.value,
                                    production_unit_id: '',
                                    production_cycle_id: '',
                                }))
                            }
                            className={nativeSelectClass}
                            required
                        >
                            {farms.map((farm) => (
                                <option key={farm.id} value={String(farm.id)}>
                                    {farm.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="task-assignee">
                            Assign to (optional)
                        </Label>
                        <select
                            id="task-assignee"
                            value={createForm.data.assigned_to_id}
                            onChange={(e) =>
                                createForm.setData(
                                    'assigned_to_id',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            <option value="">Unassigned</option>
                            {assignees.map((member) => (
                                <option
                                    key={member.id}
                                    value={String(member.id)}
                                >
                                    {member.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="task-unit">Unit (optional)</Label>
                        <select
                            id="task-unit"
                            value={createForm.data.production_unit_id}
                            onChange={(e) =>
                                createForm.setData(
                                    'production_unit_id',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            <option value="">All units</option>
                            {(selectedTaskFarm?.productionUnits ?? []).map(
                                (u) => (
                                    <option key={u.id} value={String(u.id)}>
                                        {u.name}
                                    </option>
                                ),
                            )}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="task-cycle">Cycle (optional)</Label>
                        <select
                            id="task-cycle"
                            value={createForm.data.production_cycle_id}
                            onChange={(e) =>
                                createForm.setData(
                                    'production_cycle_id',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            <option value="">None</option>
                            {(selectedTaskFarm?.productionCycles ?? []).map(
                                (c) => (
                                    <option key={c.id} value={String(c.id)}>
                                        {c.name}
                                    </option>
                                ),
                            )}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="task-due">Due date</Label>
                        <Input
                            id="task-due"
                            type="date"
                            value={createForm.data.due_on}
                            onChange={(e) =>
                                createForm.setData('due_on', e.target.value)
                            }
                            required
                        />
                        <InputError message={createForm.errors.due_on} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="task-reminder">
                            Reminder (optional)
                        </Label>
                        <Input
                            id="task-reminder"
                            type="datetime-local"
                            value={createForm.data.reminder_at}
                            onChange={(e) =>
                                createForm.setData(
                                    'reminder_at',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="task-type">Activity type</Label>
                        <Input
                            id="task-type"
                            value={createForm.data.activity_type}
                            onChange={(e) =>
                                createForm.setData(
                                    'activity_type',
                                    e.target.value,
                                )
                            }
                            placeholder="e.g. Vaccination, Feed refill"
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="task-status">Initial status</Label>
                        <select
                            id="task-status"
                            value={createForm.data.status}
                            onChange={(e) =>
                                createForm.setData('status', e.target.value)
                            }
                            className={nativeSelectClass}
                        >
                            {options.taskStatuses.map((s) => (
                                <option key={s.value} value={s.value}>
                                    {s.label}
                                </option>
                            ))}
                        </select>
                    </div>
                    {createNeedsReason && (
                        <div className="grid gap-1.5 sm:col-span-2">
                            <Label htmlFor="task-reason">Status reason</Label>
                            <Input
                                id="task-reason"
                                value={createForm.data.status_reason}
                                onChange={(e) =>
                                    createForm.setData(
                                        'status_reason',
                                        e.target.value,
                                    )
                                }
                                required
                            />
                            <InputError
                                message={createForm.errors.status_reason}
                            />
                        </div>
                    )}
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="task-desc">Description</Label>
                        <textarea
                            id="task-desc"
                            rows={2}
                            value={createForm.data.description}
                            onChange={(e) =>
                                createForm.setData(
                                    'description',
                                    e.target.value,
                                )
                            }
                            className={nativeTextareaClass}
                        />
                    </div>
                    {investorMode && (
                        <label className="flex items-center gap-2 text-sm sm:col-span-2">
                            <input
                                type="checkbox"
                                checked={createForm.data.investor_visible}
                                onChange={(e) =>
                                    createForm.setData(
                                        'investor_visible',
                                        e.target.checked,
                                    )
                                }
                                className="size-4 accent-primary"
                            />
                            <span>Visible in investor portal</span>
                        </label>
                    )}
                    <div className="sm:col-span-2">
                        <Button
                            type="submit"
                            disabled={createForm.processing}
                            className="w-full sm:w-auto"
                        >
                            Save task
                        </Button>
                    </div>
                </form>
            </SlideOverForm>

            {/* Update Status Slide-Over */}
            <SlideOverForm
                open={statusModalTask !== null}
                onOpenChange={(open) => {
                    if (!open) {
                        setStatusModalTask(null);
                    }
                }}
                title="Update task status"
                description={statusModalTask?.title}
            >
                <form onSubmit={submitStatus} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="update-task-status">Status</Label>
                        <select
                            id="update-task-status"
                            value={statusForm.data.status}
                            onChange={(e) =>
                                statusForm.setData('status', e.target.value)
                            }
                            className={nativeSelectClass}
                        >
                            {options.taskStatuses.map((s) => (
                                <option key={s.value} value={s.value}>
                                    {s.label}
                                </option>
                            ))}
                        </select>
                        <InputError message={statusForm.errors.status} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="update-task-reason">
                            Reason{' '}
                            {statusNeedsReason ? '(required)' : '(optional)'}
                        </Label>
                        <textarea
                            id="update-task-reason"
                            rows={3}
                            value={statusForm.data.status_reason}
                            onChange={(e) =>
                                statusForm.setData(
                                    'status_reason',
                                    e.target.value,
                                )
                            }
                            className={nativeTextareaClass}
                            required={statusNeedsReason}
                        />
                        <InputError message={statusForm.errors.status_reason} />
                    </div>
                    <Button type="submit" disabled={statusForm.processing}>
                        Save status
                    </Button>
                </form>
            </SlideOverForm>
        </div>
    );
}
