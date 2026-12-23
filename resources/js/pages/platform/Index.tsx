import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/react';
import {
    Layers,
    MessageSquare,
    Plus,
    Power,
    Search,
    ShieldCheck,
    Sparkles,
    Trash2,
    UserCheck,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import { InputError } from '@/components/common/InputError';
import { Pagination } from '@/components/common/Pagination';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { routes } from '@/routes';
import type { Paginator } from '@/types/ui';

type Workspace = {
    id: number;
    name: string;
    slug: string;
    is_personal?: boolean;
    farms_count?: number;
    memberships_count?: number;
    plan?: 'starter' | 'pro' | 'investor';
    plan_label?: string;
};

type PlanOption = {
    value: 'starter' | 'pro' | 'investor';
    label: string;
    description: string;
};

type Farm = {
    id: number;
    name: string;
    farm_type: string;
    status: string;
    location: string | null;
    contact_name: string | null;
    contact_phone: string | null;
    description: string | null;
    production_units_count?: number;
    production_cycles_count?: number;
    investor_agreements_count?: number;
    team: Workspace;
};

type PlatformUser = {
    id: number;
    name: string;
    email: string | null;
    platform_role: string | null;
    whatsapp_linked?: boolean;
    whatsapp_last_inbound_at?: string | null;
    teams: Array<Workspace & { pivot: { role: string } }>;
};

type AuditEvent = {
    id: number;
    action: string;
    reason: string | null;
    created_at: string;
    actor: { name: string } | null;
    team: { name: string } | null;
};

type PlatformIndexProps = {
    search: string;
    counts: { farms: number; users: number; teams: number };
    farms: Paginator<Farm>;
    users: Paginator<PlatformUser>;
    workspaces: Workspace[];
    plans: PlanOption[];
    roles: Array<{ value: string; label: string }>;
    farmTypes: Array<{ value: string; label: string }>;
    auditEvents: AuditEvent[];
};

function farmStatusVariant(
    status: string,
): 'default' | 'secondary' | 'outline' {
    if (status === 'active') {
        return 'default';
    }

    if (status === 'inactive') {
        return 'secondary';
    }

    return 'outline';
}

export default function PlatformIndex({
    search: initialSearch,
    counts,
    farms,
    users,
    workspaces,
    plans,
    roles,
    farmTypes,
    auditEvents,
}: PlatformIndexProps) {
    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Platform administration',
                    href: routes.platform.index(),
                },
            ],
        });
    }, []);

    const [tab, setTab] = useState<'farms' | 'workspaces' | 'users' | 'audit'>(
        'farms',
    );
    const [search, setSearch] = useState(initialSearch);

    const [accessWorkspace, setAccessWorkspace] = useState<Workspace | null>(
        null,
    );
    const [accessOpen, setAccessOpen] = useState(false);
    const accessForm = useForm({ team_id: 0, reason: '' });

    const [impersonateTarget, setImpersonateTarget] =
        useState<PlatformUser | null>(null);
    const [impersonateOpen, setImpersonateOpen] = useState(false);
    const impersonateForm = useForm({ user_id: 0, reason: '' });

    const [statusTarget, setStatusTarget] = useState<Farm | null>(null);
    const [statusOpen, setStatusOpen] = useState(false);
    const statusForm = useForm({ status: 'inactive', reason: '' });

    const [deleteTarget, setDeleteTarget] = useState<Farm | null>(null);
    const [deleteOpen, setDeleteOpen] = useState(false);
    const deleteForm = useForm({ confirm_name: '', reason: '' });

    const [planTarget, setPlanTarget] = useState<Workspace | null>(null);
    const [planOpen, setPlanOpen] = useState(false);
    const planForm = useForm<{
        plan: 'starter' | 'pro' | 'investor';
        reason: string;
    }>({
        plan: 'starter',
        reason: '',
    });

    const [farmOpen, setFarmOpen] = useState(false);
    const [farmId, setFarmId] = useState<number | null>(null);
    const farmForm = useForm({
        team_id: '',
        name: '',
        farm_type: 'crop',
        status: 'active',
        location: '',
        contact_name: '',
        contact_phone: '',
        description: '',
        reason: '',
    });

    const [userOpen, setUserOpen] = useState(false);
    const [selectedUser, setSelectedUser] = useState<PlatformUser | null>(null);
    const userForm = useForm({ name: '', reason: '' });
    const membershipForm = useForm({
        team_id: '',
        role: 'operator',
        reason: '',
    });

    const filteredWorkspaces = useMemo(() => {
        const q = search.trim().toLowerCase();

        if (!q) {
            return workspaces;
        }

        return workspaces.filter(
            (workspace) =>
                workspace.name.toLowerCase().includes(q) ||
                workspace.slug.toLowerCase().includes(q),
        );
    }, [search, workspaces]);

    const currentMembership = useMemo(
        () =>
            selectedUser?.teams.find(
                (team) => String(team.id) === membershipForm.data.team_id,
            ),
        [membershipForm.data.team_id, selectedUser],
    );
    const isWorkspaceOwner = currentMembership?.pivot.role === 'owner';

    const runSearch = (event: FormEvent) => {
        event.preventDefault();
        router.get(
            routes.platform.index(
                search.trim() ? { search: search.trim() } : undefined,
            ),
            {},
            { preserveState: true, preserveScroll: true, replace: true },
        );
    };

    const openWorkspace = (workspace: Workspace) => {
        setAccessWorkspace(workspace);
        accessForm.setData({ team_id: workspace.id, reason: '' });
        accessForm.clearErrors();
        setAccessOpen(true);
    };

    const enterWorkspaceRecords = (event: FormEvent) => {
        event.preventDefault();
        accessForm.post(routes.platform.access.store());
    };

    const openImpersonate = (user: PlatformUser) => {
        setImpersonateTarget(user);
        impersonateForm.setData({ user_id: user.id, reason: '' });
        impersonateForm.clearErrors();
        setImpersonateOpen(true);
    };

    const submitImpersonation = (event: FormEvent) => {
        event.preventDefault();
        impersonateForm.post(routes.platform.impersonate.store(), {
            preserveState: false,
            preserveScroll: true,
            onSuccess: () => setImpersonateOpen(false),
        });
    };

    const openFarmStatus = (farm: Farm) => {
        setStatusTarget(farm);
        statusForm.setData({
            status: farm.status === 'active' ? 'inactive' : 'active',
            reason: '',
        });
        statusForm.clearErrors();
        setStatusOpen(true);
    };

    const submitFarmStatus = (event: FormEvent) => {
        event.preventDefault();

        if (!statusTarget) {
            return;
        }

        statusForm.patch(routes.platform.farms.statusUpdate(statusTarget.id), {
            preserveScroll: true,
            onSuccess: () => setStatusOpen(false),
        });
    };

    const openDeleteFarm = (farm: Farm) => {
        setDeleteTarget(farm);
        deleteForm.setData({ confirm_name: '', reason: '' });
        deleteForm.clearErrors();
        setDeleteOpen(true);
    };

    const submitDeleteFarm = (event: FormEvent) => {
        event.preventDefault();

        if (!deleteTarget) {
            return;
        }

        deleteForm.delete(routes.platform.farms.destroy(deleteTarget.id), {
            preserveScroll: true,
            onSuccess: () => setDeleteOpen(false),
        });
    };

    const openWorkspacePlan = (workspace: Workspace) => {
        setPlanTarget(workspace);
        planForm.setData({
            plan: workspace.plan ?? 'investor',
            reason: '',
        });
        planForm.clearErrors();
        setPlanOpen(true);
    };

    const submitWorkspacePlan = (event: FormEvent) => {
        event.preventDefault();

        if (!planTarget) {
            return;
        }

        planForm.patch(routes.platform.workspaces.planUpdate(planTarget.slug), {
            preserveScroll: true,
            onSuccess: () => setPlanOpen(false),
        });
    };

    const editFarm = (farm?: Farm) => {
        farmForm.clearErrors();
        setFarmId(farm?.id ?? null);

        if (farm) {
            farmForm.setData({
                team_id: String(farm.team.id),
                name: farm.name,
                farm_type: farm.farm_type,
                status: farm.status,
                location: farm.location ?? '',
                contact_name: farm.contact_name ?? '',
                contact_phone: farm.contact_phone ?? '',
                description: farm.description ?? '',
                reason: '',
            });
        } else {
            farmForm.setData({
                team_id: workspaces[0] ? String(workspaces[0].id) : '',
                name: '',
                farm_type: farmTypes[0]?.value ?? 'crop',
                status: 'active',
                location: '',
                contact_name: '',
                contact_phone: '',
                description: '',
                reason: '',
            });
        }

        setFarmOpen(true);
    };

    const saveFarm = (event: FormEvent) => {
        event.preventDefault();
        const options = {
            preserveScroll: true,
            onSuccess: () => setFarmOpen(false),
        };

        if (farmId) {
            farmForm.transform((fields) => ({
                name: fields.name,
                farm_type: fields.farm_type,
                status: fields.status,
                location: fields.location || null,
                contact_name: fields.contact_name || null,
                contact_phone: fields.contact_phone || null,
                description: fields.description || null,
                reason: fields.reason,
            }));
            farmForm.patch(routes.platform.farms.update(farmId), options);
        } else {
            farmForm.transform((fields) => ({
                team_id: Number(fields.team_id),
                name: fields.name,
                farm_type: fields.farm_type,
                location: fields.location || null,
                contact_name: fields.contact_name || null,
                contact_phone: fields.contact_phone || null,
                description: fields.description || null,
                reason: fields.reason,
            }));
            farmForm.post(routes.platform.farms.store(), options);
        }
    };

    const editUser = (user: PlatformUser) => {
        setSelectedUser(user);
        userForm.setData({ name: user.name, reason: '' });
        userForm.clearErrors();
        const firstTeam = user.teams[0];
        membershipForm.setData({
            team_id: firstTeam ? String(firstTeam.id) : '',
            role: firstTeam?.pivot.role ?? 'operator',
            reason: '',
        });
        membershipForm.clearErrors();
        setUserOpen(true);
    };

    const saveUser = (event: FormEvent) => {
        event.preventDefault();

        if (!selectedUser) {
            return;
        }

        userForm.patch(routes.platform.users.update(selectedUser.id), {
            preserveScroll: true,
            onSuccess: () => setUserOpen(false),
        });
    };

    const saveMembership = (event: FormEvent) => {
        event.preventDefault();

        if (!selectedUser) {
            return;
        }

        membershipForm.transform((fields) => ({
            team_id: Number(fields.team_id),
            role: fields.role,
            reason: fields.reason,
        }));
        membershipForm.put(
            routes.platform.memberships.update(selectedUser.id),
            {
                preserveScroll: true,
                onSuccess: () => setUserOpen(false),
            },
        );
    };

    return (
        <div className="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-6">
            <Head title="Platform administration" />

            <header className="rounded-2xl border bg-[#1b4d3e] p-6 text-white shadow-xs">
                <div className="mb-3 flex items-center gap-2 text-xs font-medium tracking-wide text-emerald-100 uppercase">
                    <ShieldCheck className="size-4" aria-hidden="true" />
                    Super Admin
                </div>
                <div className="flex flex-wrap items-end justify-between gap-4">
                    <div className="space-y-1.5">
                        <h1 className="text-2xl font-semibold tracking-tight md:text-3xl">
                            Platform administration
                        </h1>
                        <p className="max-w-2xl text-sm text-emerald-50/85">
                            Manage farms, workspace plans, user access, and
                            audited support sessions across Farmwell.
                        </p>
                    </div>
                    <div className="flex flex-wrap gap-2">
                        <Button asChild variant="secondary" size="sm">
                            <Link href={routes.platform.aiUsage.index()}>
                                <Sparkles
                                    className="mr-1.5 size-3.5"
                                    aria-hidden="true"
                                />
                                AI Usage &amp; Costs
                            </Link>
                        </Button>
                        <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            onClick={() => editFarm()}
                        >
                            <Plus
                                className="mr-1.5 size-3.5"
                                aria-hidden="true"
                            />
                            Add farm
                        </Button>
                    </div>
                </div>

                <div className="mt-5 grid grid-cols-3 gap-3 text-sm sm:max-w-md">
                    <div className="rounded-xl bg-white/10 p-3">
                        <p className="text-xs text-emerald-100">Farms</p>
                        <p className="mt-1 text-xl font-semibold tabular-nums">
                            {counts.farms}
                        </p>
                    </div>
                    <div className="rounded-xl bg-white/10 p-3">
                        <p className="text-xs text-emerald-100">Workspaces</p>
                        <p className="mt-1 text-xl font-semibold tabular-nums">
                            {counts.teams}
                        </p>
                    </div>
                    <div className="rounded-xl bg-white/10 p-3">
                        <p className="text-xs text-emerald-100">Users</p>
                        <p className="mt-1 text-xl font-semibold tabular-nums">
                            {counts.users}
                        </p>
                    </div>
                </div>
            </header>

            <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                <div
                    role="tablist"
                    aria-label="Platform sections"
                    className="flex flex-wrap gap-2"
                >
                    {(
                        [
                            { id: 'farms', label: `Farms (${counts.farms})` },
                            {
                                id: 'workspaces',
                                label: `Workspaces (${counts.teams})`,
                            },
                            { id: 'users', label: `Users (${counts.users})` },
                            { id: 'audit', label: 'Audit log' },
                        ] as const
                    ).map((item) => (
                        <Button
                            key={item.id}
                            role="tab"
                            aria-selected={tab === item.id}
                            type="button"
                            size="sm"
                            variant={tab === item.id ? 'default' : 'outline'}
                            onClick={() => setTab(item.id)}
                        >
                            {item.label}
                        </Button>
                    ))}
                </div>

                {tab !== 'audit' && (
                    <form
                        onSubmit={runSearch}
                        className="flex w-full gap-2 sm:max-w-xs"
                    >
                        <div className="relative flex-1">
                            <Search
                                className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
                                aria-hidden="true"
                            />
                            <Input
                                value={search}
                                onChange={(e) => setSearch(e.target.value)}
                                placeholder="Search farms, users, workspaces..."
                                className="pl-8"
                            />
                        </div>
                        <Button type="submit" variant="outline" size="sm">
                            Search
                        </Button>
                    </form>
                )}
            </div>

            {tab === 'farms' && (
                <section className="space-y-4">
                    <h2 className="text-lg font-semibold">
                        All farms{' '}
                        <span className="text-sm font-normal text-muted-foreground">
                            ({farms.total})
                        </span>
                    </h2>
                    {farms.data.length === 0 ? (
                        <p className="rounded-xl border border-dashed p-8 text-center text-muted-foreground">
                            No farms match your search.
                        </p>
                    ) : (
                        <div className="grid gap-4 md:grid-cols-2">
                            {farms.data.map((farm) => (
                                <article
                                    key={farm.id}
                                    className="flex flex-col gap-4 rounded-xl border bg-card p-5"
                                >
                                    <div className="flex items-start justify-between gap-3">
                                        <div className="min-w-0">
                                            <p className="text-xs font-medium tracking-wide text-muted-foreground uppercase">
                                                {farm.team.name}
                                            </p>
                                            <h3 className="mt-1 text-lg font-semibold">
                                                {farm.name}
                                            </h3>
                                            <p className="mt-1 text-sm text-muted-foreground">
                                                {farm.location ||
                                                    'Location not recorded'}{' '}
                                                · {farm.farm_type}
                                            </p>
                                        </div>
                                        <div className="flex flex-wrap items-center gap-1.5">
                                            {farm.team.plan_label && (
                                                <Badge variant="outline">
                                                    {farm.team.plan_label}
                                                </Badge>
                                            )}
                                            <Badge
                                                variant={farmStatusVariant(
                                                    farm.status,
                                                )}
                                            >
                                                {farm.status === 'active'
                                                    ? 'Active'
                                                    : farm.status === 'inactive'
                                                      ? 'Inactive'
                                                      : 'Archived'}
                                            </Badge>
                                        </div>
                                    </div>
                                    <div className="flex flex-wrap gap-2">
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() => editFarm(farm)}
                                        >
                                            Edit farm details
                                        </Button>
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() =>
                                                openWorkspace(farm.team)
                                            }
                                        >
                                            Open workspace records
                                        </Button>
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() => openFarmStatus(farm)}
                                        >
                                            <Power
                                                className="mr-1.5 size-3.5"
                                                aria-hidden="true"
                                            />
                                            {farm.status === 'active'
                                                ? 'Deactivate'
                                                : 'Activate'}
                                        </Button>
                                        <Button
                                            type="button"
                                            variant="destructive"
                                            size="sm"
                                            onClick={() => openDeleteFarm(farm)}
                                        >
                                            <Trash2
                                                className="mr-1.5 size-3.5"
                                                aria-hidden="true"
                                            />
                                            Delete farm
                                        </Button>
                                    </div>
                                </article>
                            ))}
                        </div>
                    )}
                    <Pagination paginator={farms} />
                </section>
            )}

            {tab === 'workspaces' && (
                <section className="space-y-4">
                    <h2 className="text-lg font-semibold">
                        All workspaces{' '}
                        <span className="text-sm font-normal text-muted-foreground">
                            ({filteredWorkspaces.length})
                        </span>
                    </h2>
                    {filteredWorkspaces.length === 0 ? (
                        <p className="rounded-xl border border-dashed p-8 text-center text-muted-foreground">
                            No workspaces match your search.
                        </p>
                    ) : (
                        <div className="grid gap-4 md:grid-cols-2">
                            {filteredWorkspaces.map((workspace) => (
                                <article
                                    key={workspace.id}
                                    data-test="platform-workspace-card"
                                    className="flex flex-col gap-4 rounded-xl border bg-card p-5"
                                >
                                    <div className="flex items-start justify-between gap-3">
                                        <div className="min-w-0">
                                            <p className="text-xs font-medium tracking-wide text-muted-foreground">
                                                /{workspace.slug}
                                            </p>
                                            <h3 className="mt-1 text-lg font-semibold">
                                                {workspace.name}
                                            </h3>
                                            <p className="mt-1 text-sm text-muted-foreground">
                                                {workspace.farms_count ?? 0}{' '}
                                                {(workspace.farms_count ??
                                                    0) === 1
                                                    ? 'farm'
                                                    : 'farms'}{' '}
                                                ·{' '}
                                                {workspace.memberships_count ??
                                                    0}{' '}
                                                {(workspace.memberships_count ??
                                                    0) === 1
                                                    ? 'member'
                                                    : 'members'}
                                            </p>
                                        </div>
                                        <Badge
                                            variant="outline"
                                            data-test="platform-workspace-plan-badge"
                                        >
                                            {workspace.plan_label ||
                                                'Investor / Pilot'}
                                        </Badge>
                                    </div>
                                    <div className="flex flex-wrap gap-2">
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() =>
                                                openWorkspace(workspace)
                                            }
                                        >
                                            Open workspace records
                                        </Button>
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            data-test="change-workspace-plan-button"
                                            onClick={() =>
                                                openWorkspacePlan(workspace)
                                            }
                                        >
                                            <Layers
                                                className="mr-1.5 size-3.5"
                                                aria-hidden="true"
                                            />
                                            Change plan
                                        </Button>
                                    </div>
                                </article>
                            ))}
                        </div>
                    )}
                </section>
            )}

            {tab === 'users' && (
                <section className="space-y-4">
                    <h2 className="text-lg font-semibold">
                        All users{' '}
                        <span className="text-sm font-normal text-muted-foreground">
                            ({users.total})
                        </span>
                    </h2>
                    {users.data.length === 0 ? (
                        <p className="rounded-xl border border-dashed p-8 text-center text-muted-foreground">
                            No users match your search.
                        </p>
                    ) : (
                        <div className="space-y-3">
                            {users.data.map((user) => (
                                <article
                                    key={user.id}
                                    className="flex flex-col justify-between gap-4 rounded-xl border bg-card p-5 sm:flex-row sm:items-center"
                                >
                                    <div className="min-w-0">
                                        <h3 className="flex flex-wrap items-center gap-2 font-semibold">
                                            <span>{user.name}</span>
                                            {user.platform_role ===
                                                'super_admin' && (
                                                <span className="text-xs text-primary">
                                                    Super Admin
                                                </span>
                                            )}
                                            {user.whatsapp_linked && (
                                                <Badge
                                                    variant="secondary"
                                                    data-test="platform-user-whatsapp-badge"
                                                    title={
                                                        user.whatsapp_last_inbound_at
                                                            ? `Last WhatsApp message: ${new Date(user.whatsapp_last_inbound_at).toLocaleString()}`
                                                            : 'WhatsApp Assistant linked'
                                                    }
                                                    className="gap-1 text-emerald-700 dark:text-emerald-300"
                                                >
                                                    <MessageSquare
                                                        className="size-3"
                                                        aria-hidden="true"
                                                    />
                                                    WhatsApp linked
                                                </Badge>
                                            )}
                                        </h3>
                                        <p className="mt-1 text-sm break-words text-muted-foreground">
                                            {user.email ||
                                                'Phone sign-in account'}
                                        </p>
                                        <div className="mt-2 flex flex-wrap gap-2">
                                            {user.teams.length > 0 ? (
                                                user.teams.map((team) => (
                                                    <span
                                                        key={team.id}
                                                        className="rounded-md bg-muted px-2 py-1 text-xs"
                                                    >
                                                        {team.name} ·{' '}
                                                        {team.pivot.role}
                                                    </span>
                                                ))
                                            ) : (
                                                <span className="text-xs text-muted-foreground">
                                                    No workspace memberships
                                                </span>
                                            )}
                                        </div>
                                    </div>
                                    <div className="flex flex-wrap gap-2 self-start sm:self-center">
                                        {user.platform_role !==
                                            'super_admin' && (
                                            <Button
                                                type="button"
                                                variant="secondary"
                                                size="sm"
                                                onClick={() =>
                                                    openImpersonate(user)
                                                }
                                            >
                                                <UserCheck
                                                    className="mr-1.5 size-3.5"
                                                    aria-hidden="true"
                                                />
                                                Impersonate
                                            </Button>
                                        )}
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() => editUser(user)}
                                        >
                                            Manage user
                                        </Button>
                                    </div>
                                </article>
                            ))}
                        </div>
                    )}
                    <Pagination paginator={users} />
                </section>
            )}

            {tab === 'audit' && (
                <section className="space-y-3">
                    <h2 className="text-lg font-semibold">
                        Recent platform changes
                    </h2>
                    <p className="text-sm text-muted-foreground">
                        The latest 20 administrative actions.
                    </p>
                    {auditEvents.length === 0 ? (
                        <p className="text-sm text-muted-foreground">
                            No platform changes recorded yet.
                        </p>
                    ) : (
                        auditEvents.map((event) => (
                            <article
                                key={event.id}
                                className="rounded-xl border bg-card p-4"
                            >
                                <p className="font-medium capitalize">
                                    {event.action
                                        .replaceAll('platform.', '')
                                        .replaceAll('_', ' ')}
                                </p>
                                {event.reason && (
                                    <p className="mt-1 text-sm">
                                        {event.reason}
                                    </p>
                                )}
                                <p className="mt-2 text-xs text-muted-foreground">
                                    {event.actor?.name || 'Authorized console'}{' '}
                                    · {event.team?.name || 'Platform'} ·{' '}
                                    {new Date(
                                        event.created_at,
                                    ).toLocaleString()}
                                </p>
                            </article>
                        ))
                    )}
                </section>
            )}

            <Dialog open={accessOpen} onOpenChange={setAccessOpen}>
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Open {accessWorkspace?.name}</DialogTitle>
                        <DialogDescription>
                            Read-only access to this workspace’s diary, finance,
                            investor records and evidence for 30 minutes. All
                            visits and downloads are audited. This includes
                            every farm in the selected workspace.
                        </DialogDescription>
                    </DialogHeader>
                    <form
                        className="grid gap-4"
                        onSubmit={enterWorkspaceRecords}
                    >
                        <div className="grid gap-2">
                            <Label htmlFor="access-reason">
                                Reason for access
                            </Label>
                            <Input
                                id="access-reason"
                                value={accessForm.data.reason}
                                onChange={(e) =>
                                    accessForm.setData('reason', e.target.value)
                                }
                                required
                                maxLength={1000}
                            />
                            <InputError
                                message={
                                    accessForm.errors.reason ||
                                    accessForm.errors.team_id
                                }
                            />
                        </div>
                        <Button type="submit" disabled={accessForm.processing}>
                            Open read-only session
                        </Button>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog open={impersonateOpen} onOpenChange={setImpersonateOpen}>
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>
                            Impersonate {impersonateTarget?.name}
                        </DialogTitle>
                        <DialogDescription>
                            Sign in directly as this user for up to 60 minutes
                            to verify or troubleshoot their workspace view. You
                            can return to Platform administration at any time
                            from the top banner.
                        </DialogDescription>
                    </DialogHeader>
                    <form className="grid gap-4" onSubmit={submitImpersonation}>
                        <div className="grid gap-2">
                            <Label htmlFor="impersonate-reason">
                                Reason for impersonation
                            </Label>
                            <Input
                                id="impersonate-reason"
                                value={impersonateForm.data.reason}
                                onChange={(e) =>
                                    impersonateForm.setData(
                                        'reason',
                                        e.target.value,
                                    )
                                }
                                placeholder="e.g., Verify onboarding flow for brother's poultry farm"
                                required
                                maxLength={1000}
                            />
                            <InputError
                                message={
                                    impersonateForm.errors.reason ||
                                    impersonateForm.errors.user_id
                                }
                            />
                        </div>
                        <Button
                            type="submit"
                            disabled={impersonateForm.processing}
                        >
                            Start impersonation session
                        </Button>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog open={farmOpen} onOpenChange={setFarmOpen}>
                <DialogContent className="max-h-[90dvh] overflow-y-auto">
                    <DialogHeader>
                        <DialogTitle>
                            {farmId ? 'Edit farm details' : 'Add a farm'}
                        </DialogTitle>
                        <DialogDescription>
                            Farm records stay in their workspace. Enter a reason
                            for the audit trail.
                        </DialogDescription>
                    </DialogHeader>
                    <form className="grid gap-4" onSubmit={saveFarm}>
                        <div className="grid gap-2">
                            <Label htmlFor="farm-workspace">Workspace</Label>
                            <select
                                id="farm-workspace"
                                value={farmForm.data.team_id}
                                disabled={Boolean(farmId)}
                                required
                                onChange={(e) =>
                                    farmForm.setData('team_id', e.target.value)
                                }
                                className="h-10 w-full rounded-md border bg-background px-3 text-sm"
                            >
                                <option value="" disabled>
                                    Select workspace
                                </option>
                                {workspaces.map((team) => (
                                    <option
                                        key={team.id}
                                        value={String(team.id)}
                                    >
                                        {team.name}
                                    </option>
                                ))}
                            </select>
                            <InputError message={farmForm.errors.team_id} />
                        </div>

                        <div className="grid gap-2">
                            <Label htmlFor="farm-name">Farm name</Label>
                            <Input
                                id="farm-name"
                                value={farmForm.data.name}
                                onChange={(e) =>
                                    farmForm.setData('name', e.target.value)
                                }
                                required
                                maxLength={255}
                            />
                            <InputError message={farmForm.errors.name} />
                        </div>

                        <div className="grid gap-2">
                            <Label htmlFor="farm-type">Farm type</Label>
                            <select
                                id="farm-type"
                                value={farmForm.data.farm_type}
                                onChange={(e) =>
                                    farmForm.setData(
                                        'farm_type',
                                        e.target.value,
                                    )
                                }
                                className="h-10 rounded-md border bg-background px-3 text-sm"
                            >
                                {farmTypes.map((type) => (
                                    <option key={type.value} value={type.value}>
                                        {type.label}
                                    </option>
                                ))}
                            </select>
                            <InputError message={farmForm.errors.farm_type} />
                        </div>

                        {farmId && (
                            <div className="grid gap-2">
                                <Label htmlFor="farm-status">Status</Label>
                                <select
                                    id="farm-status"
                                    value={farmForm.data.status}
                                    onChange={(e) =>
                                        farmForm.setData(
                                            'status',
                                            e.target.value,
                                        )
                                    }
                                    className="h-10 rounded-md border bg-background px-3 text-sm"
                                >
                                    <option value="active">Active</option>
                                    <option value="inactive">Inactive</option>
                                    <option value="archived">Archived</option>
                                </select>
                                <InputError message={farmForm.errors.status} />
                            </div>
                        )}

                        {(
                            [
                                { key: 'location', label: 'Location' },
                                { key: 'contact_name', label: 'Contact name' },
                                {
                                    key: 'contact_phone',
                                    label: 'Contact phone',
                                },
                                { key: 'description', label: 'Description' },
                            ] as const
                        ).map((field) => (
                            <div key={field.key} className="grid gap-2">
                                <Label htmlFor={`farm-${field.key}`}>
                                    {field.label}
                                </Label>
                                <Input
                                    id={`farm-${field.key}`}
                                    value={farmForm.data[field.key]}
                                    onChange={(e) =>
                                        farmForm.setData(
                                            field.key,
                                            e.target.value,
                                        )
                                    }
                                />
                                <InputError
                                    message={farmForm.errors[field.key]}
                                />
                            </div>
                        ))}

                        <div className="grid gap-2">
                            <Label htmlFor="farm-reason">
                                Reason for change
                            </Label>
                            <Input
                                id="farm-reason"
                                value={farmForm.data.reason}
                                onChange={(e) =>
                                    farmForm.setData('reason', e.target.value)
                                }
                                required
                                maxLength={1000}
                            />
                            <InputError message={farmForm.errors.reason} />
                        </div>

                        <Button type="submit" disabled={farmForm.processing}>
                            {farmForm.processing ? 'Saving…' : 'Save farm'}
                        </Button>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog open={userOpen} onOpenChange={setUserOpen}>
                <DialogContent className="max-h-[90dvh] overflow-y-auto">
                    <DialogHeader>
                        <DialogTitle>Manage {selectedUser?.name}</DialogTitle>
                        <DialogDescription>
                            Profile and workspace access changes are audited.
                            Account sign-in details and workspace ownership stay
                            protected.
                        </DialogDescription>
                    </DialogHeader>

                    <form className="grid gap-3" onSubmit={saveUser}>
                        <div className="grid gap-2">
                            <Label htmlFor="user-name">Display name</Label>
                            <Input
                                id="user-name"
                                value={userForm.data.name}
                                onChange={(e) =>
                                    userForm.setData('name', e.target.value)
                                }
                                required
                                maxLength={255}
                            />
                            <InputError message={userForm.errors.name} />
                        </div>
                        <div className="grid gap-2">
                            <Label htmlFor="user-reason">
                                Reason for profile change
                            </Label>
                            <Input
                                id="user-reason"
                                value={userForm.data.reason}
                                onChange={(e) =>
                                    userForm.setData('reason', e.target.value)
                                }
                                required
                                maxLength={1000}
                            />
                            <InputError message={userForm.errors.reason} />
                        </div>
                        <Button type="submit" disabled={userForm.processing}>
                            Save profile
                        </Button>
                    </form>

                    <form
                        className="mt-3 grid gap-3 border-t pt-5"
                        onSubmit={saveMembership}
                    >
                        <h3 className="font-semibold">Workspace access</h3>
                        <div className="grid gap-2">
                            <Label htmlFor="member-workspace">Workspace</Label>
                            <select
                                id="member-workspace"
                                value={membershipForm.data.team_id}
                                required
                                onChange={(e) => {
                                    const nextTeamId = e.target.value;
                                    const nextMember = selectedUser?.teams.find(
                                        (t) => String(t.id) === nextTeamId,
                                    );
                                    membershipForm.setData({
                                        ...membershipForm.data,
                                        team_id: nextTeamId,
                                        role:
                                            nextMember?.pivot.role ??
                                            'operator',
                                    });
                                }}
                                className="h-10 rounded-md border bg-background px-3 text-sm"
                            >
                                <option value="" disabled>
                                    Select workspace
                                </option>
                                {workspaces.map((team) => (
                                    <option
                                        key={team.id}
                                        value={String(team.id)}
                                    >
                                        {team.name}
                                    </option>
                                ))}
                            </select>
                            <InputError
                                message={membershipForm.errors.team_id}
                            />
                        </div>

                        <div className="grid gap-2">
                            <Label htmlFor="member-role">New role</Label>
                            <select
                                id="member-role"
                                value={membershipForm.data.role}
                                disabled={isWorkspaceOwner}
                                onChange={(e) =>
                                    membershipForm.setData(
                                        'role',
                                        e.target.value,
                                    )
                                }
                                className="h-10 rounded-md border bg-background px-3 text-sm"
                            >
                                {isWorkspaceOwner && (
                                    <option value="owner">Owner</option>
                                )}
                                {roles.map((role) => (
                                    <option key={role.value} value={role.value}>
                                        {role.label}
                                    </option>
                                ))}
                                <option
                                    value="remove"
                                    disabled={!currentMembership}
                                >
                                    Remove workspace access
                                </option>
                            </select>
                            {membershipForm.data.team_id && (
                                <p className="text-sm text-muted-foreground">
                                    {isWorkspaceOwner
                                        ? 'Workspace ownership cannot be changed here.'
                                        : currentMembership
                                          ? `Current role: ${currentMembership.pivot.role}`
                                          : 'This user currently has no access to this workspace.'}
                                </p>
                            )}
                            <InputError message={membershipForm.errors.role} />
                        </div>

                        <div className="grid gap-2">
                            <Label htmlFor="member-reason">
                                Reason for access change
                            </Label>
                            <Input
                                id="member-reason"
                                value={membershipForm.data.reason}
                                onChange={(e) =>
                                    membershipForm.setData(
                                        'reason',
                                        e.target.value,
                                    )
                                }
                                required
                                maxLength={1000}
                            />
                            <InputError
                                message={membershipForm.errors.reason}
                            />
                        </div>

                        <Button
                            type="submit"
                            variant="outline"
                            disabled={
                                membershipForm.processing ||
                                isWorkspaceOwner ||
                                !membershipForm.data.team_id
                            }
                        >
                            Apply access change
                        </Button>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog open={statusOpen} onOpenChange={setStatusOpen}>
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>
                            {statusForm.data.status === 'active'
                                ? 'Activate'
                                : statusForm.data.status === 'archived'
                                  ? 'Archive'
                                  : 'Deactivate'}{' '}
                            {statusTarget?.name}
                        </DialogTitle>
                        <DialogDescription>
                            Updating farm status preserves all existing units,
                            cycles, financial entries, and audit history.
                        </DialogDescription>
                    </DialogHeader>
                    <form className="grid gap-4" onSubmit={submitFarmStatus}>
                        <div className="grid gap-2">
                            <Label htmlFor="farm-status-choice">
                                New status
                            </Label>
                            <select
                                id="farm-status-choice"
                                value={statusForm.data.status}
                                onChange={(e) =>
                                    statusForm.setData('status', e.target.value)
                                }
                                className="h-10 rounded-md border bg-background px-3 text-sm"
                            >
                                <option value="active">Active</option>
                                <option value="inactive">Inactive</option>
                                <option value="archived">Archived</option>
                            </select>
                            <InputError message={statusForm.errors.status} />
                        </div>
                        <div className="grid gap-2">
                            <Label htmlFor="farm-status-reason">
                                Reason for status change
                            </Label>
                            <Input
                                id="farm-status-reason"
                                value={statusForm.data.reason}
                                onChange={(e) =>
                                    statusForm.setData('reason', e.target.value)
                                }
                                required
                                maxLength={1000}
                            />
                            <InputError message={statusForm.errors.reason} />
                        </div>
                        <Button type="submit" disabled={statusForm.processing}>
                            {statusForm.processing
                                ? 'Updating…'
                                : 'Save status change'}
                        </Button>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog open={deleteOpen} onOpenChange={setDeleteOpen}>
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Delete {deleteTarget?.name}</DialogTitle>
                        <DialogDescription>
                            This permanently deletes {deleteTarget?.name} in{' '}
                            {deleteTarget?.team.name} along with{' '}
                            {deleteTarget?.production_units_count ?? 0} units,{' '}
                            {deleteTarget?.production_cycles_count ?? 0} cycles,
                            and {deleteTarget?.investor_agreements_count ?? 0}{' '}
                            investor agreements. This action cannot be undone.
                        </DialogDescription>
                    </DialogHeader>
                    <form className="grid gap-4" onSubmit={submitDeleteFarm}>
                        <div className="grid gap-2">
                            <Label htmlFor="delete-farm-confirm">
                                Type &ldquo;{deleteTarget?.name}&rdquo; to
                                confirm
                            </Label>
                            <Input
                                id="delete-farm-confirm"
                                value={deleteForm.data.confirm_name}
                                onChange={(e) =>
                                    deleteForm.setData(
                                        'confirm_name',
                                        e.target.value,
                                    )
                                }
                                required
                                maxLength={255}
                            />
                            <InputError
                                message={deleteForm.errors.confirm_name}
                            />
                        </div>
                        <div className="grid gap-2">
                            <Label htmlFor="delete-farm-reason">
                                Reason for deletion
                            </Label>
                            <Input
                                id="delete-farm-reason"
                                value={deleteForm.data.reason}
                                onChange={(e) =>
                                    deleteForm.setData('reason', e.target.value)
                                }
                                required
                                maxLength={1000}
                            />
                            <InputError message={deleteForm.errors.reason} />
                        </div>
                        <Button
                            type="submit"
                            variant="destructive"
                            disabled={
                                deleteForm.processing ||
                                deleteForm.data.confirm_name !==
                                    deleteTarget?.name
                            }
                        >
                            {deleteForm.processing
                                ? 'Deleting…'
                                : 'Permanently delete farm'}
                        </Button>
                    </form>
                </DialogContent>
            </Dialog>

            <Dialog open={planOpen} onOpenChange={setPlanOpen}>
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>
                            Change plan for {planTarget?.name}
                        </DialogTitle>
                        <DialogDescription>
                            Switching a workspace plan immediately updates farm
                            limits, team seat capacity, SMS phone invitations,
                            Investor Portal access, and AI summaries.
                        </DialogDescription>
                    </DialogHeader>
                    <form className="grid gap-4" onSubmit={submitWorkspacePlan}>
                        <div className="grid gap-2">
                            <Label htmlFor="workspace-plan-choice">
                                Plan tier
                            </Label>
                            <select
                                id="workspace-plan-choice"
                                value={planForm.data.plan}
                                onChange={(e) =>
                                    planForm.setData(
                                        'plan',
                                        e.target.value as
                                            'starter' | 'pro' | 'investor',
                                    )
                                }
                                className="h-10 rounded-md border bg-background px-3 text-sm"
                            >
                                {plans.map((option) => (
                                    <option
                                        key={option.value}
                                        value={option.value}
                                    >
                                        {option.label}
                                    </option>
                                ))}
                            </select>
                            <p className="text-xs text-muted-foreground">
                                {
                                    plans.find(
                                        (option) =>
                                            option.value === planForm.data.plan,
                                    )?.description
                                }
                            </p>
                            <InputError message={planForm.errors.plan} />
                        </div>
                        <div className="grid gap-2">
                            <Label htmlFor="workspace-plan-reason">
                                Reason for plan change
                            </Label>
                            <Input
                                id="workspace-plan-reason"
                                value={planForm.data.reason}
                                onChange={(e) =>
                                    planForm.setData('reason', e.target.value)
                                }
                                placeholder="e.g., Upgraded brother's poultry farm after payment"
                                required
                                maxLength={1000}
                            />
                            <InputError message={planForm.errors.reason} />
                        </div>
                        <Button type="submit" disabled={planForm.processing}>
                            {planForm.processing
                                ? 'Saving…'
                                : 'Save workspace plan'}
                        </Button>
                    </form>
                </DialogContent>
            </Dialog>
        </div>
    );
}
