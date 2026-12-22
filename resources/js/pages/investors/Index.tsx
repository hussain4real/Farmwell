import {
    Form,
    Head,
    Link,
    resetLayoutProps,
    setLayoutProps,
    usePage,
} from '@inertiajs/react';
import {
    ArrowRight,
    FileUp,
    Handshake,
    MessageSquare,
    Paperclip,
    Pencil,
    Plus,
    Settings2,
    ShieldCheck,
    UserPlus,
    Users,
} from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { CurrencyDisplay } from '@/components/common/CurrencyDisplay';
import { DateDisplay } from '@/components/common/DateDisplay';
import { EmptyState } from '@/components/common/EmptyState';
import { FarmTypeBadge } from '@/components/common/FarmTypeBadge';
import { Heading } from '@/components/common/Heading';
import { InputError } from '@/components/common/InputError';
import { MetricCard } from '@/components/common/MetricCard';
import { PageHero } from '@/components/common/PageHero';
import { SlideOverForm } from '@/components/common/SlideOverForm';
import { StatusBadge } from '@/components/common/StatusBadge';
import type { StatusBadgeTone } from '@/components/common/StatusBadge';
import { InviteInvestorModal } from '@/components/investors/InviteInvestorModal';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { routes } from '@/routes';
import type {
    InvestorApprovalSettings,
    InvestorExpenseCategory,
    InvestorFarm,
    InvestorInviteContext,
    InvestorManagementAgreement,
    InvestorManagementSummary,
    InvestorOptions,
    InvestorPermissions,
    InvestorUser,
} from '@/types/investors';

type Props = {
    permissions: InvestorPermissions;
    approvalSettings: InvestorApprovalSettings;
    investors: InvestorUser[];
    farms: InvestorFarm[];
    categories: InvestorExpenseCategory[];
    agreements: InvestorManagementAgreement[];
    summary?: InvestorManagementSummary;
    inviteContext?: InvestorInviteContext;
    options: Pick<
        InvestorOptions,
        'agreementStatuses' | 'capitalRecoveryRules'
    >;
};

function agreementStatusTone(status: string): StatusBadgeTone {
    switch (status) {
        case 'active': {
            return 'success';
        }

        case 'completed': {
            return 'info';
        }

        case 'suspended': {
            return 'warning';
        }

        case 'cancelled': {
            return 'danger';
        }

        default: {
            return 'secondary';
        }
    }
}

function fundingPercentFor(
    agreement: InvestorManagementAgreement,
): number | null {
    if (!(agreement.amountCommittedMinor > 0)) {
        return null;
    }

    return Math.min(
        100,
        Math.round(
            (agreement.amountFundedMinor / agreement.amountCommittedMinor) *
                100,
        ),
    );
}

export default function InvestorsIndex({
    permissions,
    approvalSettings,
    investors,
    farms,
    categories,
    agreements,
    summary,
    inviteContext,
    options,
}: Props) {
    const { props: sharedProps } = usePage();
    const currentTeam = sharedProps.currentTeam ?? null;
    const currentTeamSlug = currentTeam?.slug ?? '';
    const allowsInvestorMode =
        sharedProps.currentTeamFeatures?.plan?.allowsInvestorMode !== false;

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: currentTeamSlug
                        ? routes.dashboard(currentTeamSlug)
                        : '/',
                },
                {
                    title: 'Investors',
                    href: currentTeamSlug
                        ? routes.investors.index(currentTeamSlug)
                        : '/',
                },
            ],
        });

        return () => resetLayoutProps();
    }, [currentTeamSlug]);

    const [createOpen, setCreateOpen] = useState(false);
    const [rulesOpen, setRulesOpen] = useState(false);
    const [inviteOpen, setInviteOpen] = useState(false);
    const [editingAgreement, setEditingAgreement] =
        useState<InvestorManagementAgreement | null>(null);
    const [qaAgreementId, setQaAgreementId] = useState<number | null>(null);
    const [statusFilter, setStatusFilter] = useState<
        'all' | 'active' | 'draft' | 'other'
    >('all');

    const [agreementFarmId, setAgreementFarmId] = useState(() =>
        farms[0]?.id ? String(farms[0].id) : '',
    );
    const [agreementCycleId, setAgreementCycleId] = useState('');
    const [agreementStatus, setAgreementStatus] = useState('active');
    const [capitalRecoveryRule, setCapitalRecoveryRule] =
        useState('capital_first');
    const [createInvestorShare, setCreateInvestorShare] = useState(40);
    const [createFarmShare, setCreateFarmShare] = useState(60);
    const [formKey, setFormKey] = useState(0);
    const [settingsKey, setSettingsKey] = useState(0);

    const [editCycleId, setEditCycleId] = useState('');
    const [editStatus, setEditStatus] = useState('active');
    const [editCapitalRule, setEditCapitalRule] = useState('capital_first');
    const [editInvestorShare, setEditInvestorShare] = useState(40);
    const [editFarmShare, setEditFarmShare] = useState(60);
    const [editFormKey, setEditFormKey] = useState(0);

    const qaAgreement = useMemo(
        () => agreements.find((item) => item.id === qaAgreementId) ?? null,
        [agreements, qaAgreementId],
    );

    const filteredAgreements = useMemo(() => {
        if (statusFilter === 'active') {
            return agreements.filter((item) => item.status === 'active');
        }

        if (statusFilter === 'draft') {
            return agreements.filter((item) => item.status === 'draft');
        }

        if (statusFilter === 'other') {
            return agreements.filter(
                (item) => item.status !== 'active' && item.status !== 'draft',
            );
        }

        return agreements;
    }, [agreements, statusFilter]);

    const selectedFarm = useMemo(
        () => farms.find((farm) => String(farm.id) === agreementFarmId),
        [agreementFarmId, farms],
    );

    const editFarmCycles = useMemo(() => {
        if (!editingAgreement) {
            return [];
        }

        return (
            farms.find((farm) => farm.id === editingAgreement.farmId)
                ?.productionCycles ?? []
        );
    }, [editingAgreement, farms]);

    const requiredCategoryIds = useMemo(
        () =>
            categories
                .filter((category) => category.requiresInvestorApproval)
                .map((category) => String(category.id)),
        [categories],
    );

    const totalQuestions =
        summary?.questionCount ??
        agreements.reduce((sum, item) => sum + (item.comments?.length ?? 0), 0);

    const updateCreateInvestorShare = (value: string) => {
        const parsed = Math.max(0, Math.min(100, Number(value) || 0));
        setCreateInvestorShare(parsed);
        setCreateFarmShare(100 - parsed);
    };

    const updateEditInvestorShare = (value: string) => {
        const parsed = Math.max(0, Math.min(100, Number(value) || 0));
        setEditInvestorShare(parsed);
        setEditFarmShare(100 - parsed);
    };

    const openEdit = (agreement: InvestorManagementAgreement) => {
        setEditingAgreement(agreement);
        setEditCycleId(
            agreement.productionCycleId
                ? String(agreement.productionCycleId)
                : '',
        );
        setEditStatus(agreement.status);
        setEditCapitalRule(agreement.capitalRecoveryRule);
        setEditInvestorShare(agreement.investorProfitSharePercentage);
        setEditFarmShare(agreement.farmProfitSharePercentage);
        setEditFormKey((current) => current + 1);
    };

    return (
        <div className="mx-auto flex w-full max-w-7xl min-w-0 flex-1 flex-col gap-6 p-4 md:p-6 lg:p-8">
            <Head title="Investors" />

            <PageHero
                eyebrow="Investor Relations"
                title="Investors & Agreements"
                description="Manage investor commitments, capital recovery terms, approval rules, and direct Q&A across your farms."
                actions={
                    <>
                        {permissions.canManageInvestorAgreements &&
                            currentTeamSlug &&
                            allowsInvestorMode && (
                                <Button
                                    type="button"
                                    variant="secondary"
                                    className="min-h-11 sm:min-h-9"
                                    onClick={() => setCreateOpen(true)}
                                >
                                    <Plus
                                        className="size-4"
                                        aria-hidden="true"
                                    />
                                    New agreement
                                </Button>
                            )}
                        {permissions.canManageApprovalRequests &&
                            currentTeamSlug && (
                                <Button
                                    type="button"
                                    variant="outline"
                                    className="min-h-11 border-white/25 bg-white/10 text-white hover:bg-white/20 hover:text-white sm:min-h-9"
                                    onClick={() => setRulesOpen(true)}
                                >
                                    <Settings2
                                        className="size-4"
                                        aria-hidden="true"
                                    />
                                    Approval rules
                                </Button>
                            )}
                        {permissions.canCreateInvitation &&
                            inviteContext &&
                            currentTeam &&
                            allowsInvestorMode && (
                                <Button
                                    type="button"
                                    variant="outline"
                                    className="min-h-11 border-white/25 bg-white/10 text-white hover:bg-white/20 hover:text-white sm:min-h-9"
                                    onClick={() => setInviteOpen(true)}
                                >
                                    <UserPlus
                                        className="size-4"
                                        aria-hidden="true"
                                    />
                                    Invite investor
                                </Button>
                            )}
                        {permissions.canViewApprovalRequests &&
                            currentTeamSlug && (
                                <Button
                                    variant="outline"
                                    asChild
                                    className="min-h-11 border-white/25 bg-white/10 text-white hover:bg-white/20 hover:text-white sm:min-h-9"
                                >
                                    <Link
                                        href={routes.investors.approvals.index(
                                            currentTeamSlug,
                                        )}
                                    >
                                        <ShieldCheck
                                            className="size-4"
                                            aria-hidden="true"
                                        />
                                        Approvals
                                        <ArrowRight
                                            className="size-4"
                                            aria-hidden="true"
                                        />
                                    </Link>
                                </Button>
                            )}
                    </>
                }
            />

            {!allowsInvestorMode && (
                <section
                    data-test="investor-mode-upgrade-notice"
                    className="rounded-xl border border-dashed border-amber-300/80 bg-amber-50/50 p-5 dark:border-amber-800/70 dark:bg-amber-950/20"
                >
                    <Heading
                        variant="small"
                        title="Investor Mode is available on the Investor / Pilot plan"
                        description="Upgrade your workspace plan to create new investor agreements and invite investor members."
                    />
                </section>
            )}

            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                <MetricCard
                    label="Investors"
                    value={summary?.investorCount ?? investors.length}
                    subtext="Workspace investor members"
                    tone="emerald"
                    icon={Users}
                />
                <MetricCard
                    label="Active agreements"
                    value={
                        summary?.activeAgreementCount ??
                        agreements.filter((a) => a.status === 'active').length
                    }
                    subtext={
                        summary?.draftAgreementCount
                            ? `${summary.draftAgreementCount} draft pending activation`
                            : 'Live investor scopes'
                    }
                    tone="cyan"
                    icon={Handshake}
                />
                <MetricCard
                    label="Pending approvals"
                    value={summary?.pendingApprovalCount ?? 0}
                    subtext="Open & clarification requests"
                    tone="amber"
                    icon={ShieldCheck}
                />
                <MetricCard
                    label="Investor questions"
                    value={totalQuestions}
                    subtext="Recorded Q&A notes across agreements"
                    tone="default"
                    icon={MessageSquare}
                />
            </div>

            {summary && summary.committedByCurrency.length > 0 && (
                <section
                    aria-label="Committed capital totals"
                    className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3"
                >
                    {summary.committedByCurrency.map((item) => (
                        <div
                            key={item.currency}
                            className="rounded-xl border bg-card p-4 text-sm shadow-xs"
                        >
                            <p className="text-xs font-medium text-muted-foreground">
                                {item.currency} committed / funded
                            </p>
                            <p className="mt-1 text-base font-semibold">
                                <CurrencyDisplay
                                    amount={item.committed}
                                    currency={item.currency}
                                />
                            </p>
                            <p className="mt-0.5 text-xs text-muted-foreground">
                                <CurrencyDisplay
                                    amount={item.funded}
                                    currency={item.currency}
                                />{' '}
                                funded
                            </p>
                        </div>
                    ))}
                </section>
            )}

            {inviteContext?.pendingInvestorInvitations &&
                inviteContext.pendingInvestorInvitations.length > 0 && (
                    <section className="rounded-2xl border bg-card p-4 shadow-xs sm:p-5">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <h2 className="text-sm font-semibold">
                                Pending investor invitations
                            </h2>
                            <Badge variant="secondary">
                                {
                                    inviteContext.pendingInvestorInvitations
                                        .length
                                }
                            </Badge>
                        </div>
                        <ul className="mt-3 divide-y text-sm">
                            {inviteContext.pendingInvestorInvitations.map(
                                (invitation) => (
                                    <li
                                        key={invitation.code}
                                        className="flex flex-wrap items-center justify-between gap-2 py-2"
                                    >
                                        <span className="font-medium">
                                            {invitation.email ??
                                                invitation.phone ??
                                                `Invitation #${invitation.code}`}
                                        </span>
                                        <div className="flex items-center gap-3 text-xs text-muted-foreground">
                                            {invitation.phoneUrl && (
                                                <a
                                                    href={invitation.phoneUrl}
                                                    className="underline underline-offset-4"
                                                >
                                                    Share phone invite link
                                                </a>
                                            )}
                                            {invitation.createdAt && (
                                                <span>
                                                    Sent{' '}
                                                    <DateDisplay
                                                        value={
                                                            invitation.createdAt
                                                        }
                                                    />
                                                </span>
                                            )}
                                        </div>
                                    </li>
                                ),
                            )}
                        </ul>
                    </section>
                )}

            <section className="space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <div>
                        <h2 className="text-lg font-semibold tracking-tight">
                            Agreement register
                        </h2>
                        <p className="text-sm text-muted-foreground">
                            Agreement scope, funding progress, terms, documents,
                            and investor Q&amp;A.
                        </p>
                    </div>

                    {agreements.length > 0 && (
                        <div
                            role="group"
                            aria-label="Filter agreements"
                            className="flex flex-wrap gap-1.5"
                        >
                            <Button
                                type="button"
                                size="sm"
                                variant={
                                    statusFilter === 'all'
                                        ? 'default'
                                        : 'outline'
                                }
                                onClick={() => setStatusFilter('all')}
                            >
                                All ({agreements.length})
                            </Button>
                            <Button
                                type="button"
                                size="sm"
                                variant={
                                    statusFilter === 'active'
                                        ? 'default'
                                        : 'outline'
                                }
                                onClick={() => setStatusFilter('active')}
                            >
                                Active
                            </Button>
                            <Button
                                type="button"
                                size="sm"
                                variant={
                                    statusFilter === 'draft'
                                        ? 'default'
                                        : 'outline'
                                }
                                onClick={() => setStatusFilter('draft')}
                            >
                                Draft
                            </Button>
                            <Button
                                type="button"
                                size="sm"
                                variant={
                                    statusFilter === 'other'
                                        ? 'default'
                                        : 'outline'
                                }
                                onClick={() => setStatusFilter('other')}
                            >
                                Completed / Other
                            </Button>
                        </div>
                    )}
                </div>

                {filteredAgreements.length > 0 ? (
                    <div className="grid gap-4 xl:grid-cols-2">
                        {filteredAgreements.map((agreement) => {
                            const fundingPercent = fundingPercentFor(agreement);

                            return (
                                <article
                                    key={agreement.id}
                                    className="flex flex-col justify-between gap-4 rounded-2xl border bg-card p-4 text-sm shadow-xs sm:p-5"
                                >
                                    <div className="space-y-4">
                                        <div className="flex flex-wrap items-start justify-between gap-3">
                                            <div className="min-w-0 space-y-1">
                                                <div className="flex flex-wrap items-center gap-2">
                                                    <FarmTypeBadge
                                                        farmType={
                                                            agreement.farmType
                                                        }
                                                        label={
                                                            agreement.farmTypeLabel
                                                        }
                                                    />
                                                    <StatusBadge
                                                        label={
                                                            agreement.statusLabel
                                                        }
                                                        tone={agreementStatusTone(
                                                            agreement.status,
                                                        )}
                                                    />
                                                    {agreement.pendingApprovalsCount >
                                                        0 && (
                                                        <Badge
                                                            variant="secondary"
                                                            className="bg-amber-100 text-amber-900 dark:bg-amber-950/70 dark:text-amber-200"
                                                        >
                                                            {
                                                                agreement.pendingApprovalsCount
                                                            }{' '}
                                                            pending
                                                        </Badge>
                                                    )}
                                                </div>
                                                <h3 className="text-base font-semibold break-words">
                                                    {agreement.title}
                                                </h3>
                                                <p className="text-xs text-muted-foreground">
                                                    {agreement.investorName} (
                                                    {agreement.investorEmail}) ·{' '}
                                                    {agreement.farmName}
                                                    {agreement.productionCycleName
                                                        ? ` · ${agreement.productionCycleName}`
                                                        : ''}
                                                </p>
                                            </div>
                                        </div>

                                        {fundingPercent !== null && (
                                            <div className="space-y-1.5">
                                                <div className="flex items-center justify-between text-xs text-muted-foreground">
                                                    <span>
                                                        Commitment funded
                                                    </span>
                                                    <span className="font-medium tabular-nums">
                                                        {fundingPercent}%
                                                    </span>
                                                </div>
                                                <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                                                    <div
                                                        className="h-full rounded-full bg-primary transition-all"
                                                        style={{
                                                            width: `${fundingPercent}%`,
                                                        }}
                                                    />
                                                </div>
                                            </div>
                                        )}

                                        <dl className="grid grid-cols-1 gap-3 rounded-xl bg-muted/40 p-3 sm:grid-cols-3">
                                            <div className="min-w-0">
                                                <dt className="text-xs text-muted-foreground">
                                                    Committed
                                                </dt>
                                                <dd className="mt-0.5 font-semibold">
                                                    <CurrencyDisplay
                                                        amount={
                                                            agreement.amountCommitted
                                                        }
                                                        currency={
                                                            agreement.currency
                                                        }
                                                    />
                                                </dd>
                                            </div>
                                            <div className="min-w-0">
                                                <dt className="text-xs text-muted-foreground">
                                                    Funded
                                                </dt>
                                                <dd className="mt-0.5 font-semibold">
                                                    <CurrencyDisplay
                                                        amount={
                                                            agreement.amountFunded
                                                        }
                                                        currency={
                                                            agreement.currency
                                                        }
                                                    />
                                                </dd>
                                            </div>
                                            <div className="min-w-0">
                                                <dt className="text-xs text-muted-foreground">
                                                    Profit split
                                                </dt>
                                                <dd className="mt-0.5 font-semibold tabular-nums">
                                                    {
                                                        agreement.investorProfitSharePercentage
                                                    }
                                                    /
                                                    {
                                                        agreement.farmProfitSharePercentage
                                                    }
                                                </dd>
                                            </div>
                                        </dl>

                                        <p className="text-xs text-muted-foreground">
                                            Recovery rule:{' '}
                                            <span className="font-medium text-foreground">
                                                {
                                                    agreement.capitalRecoveryRuleLabel
                                                }
                                            </span>
                                        </p>

                                        {agreement.publicNotes && (
                                            <p className="break-words">
                                                {agreement.publicNotes}
                                            </p>
                                        )}

                                        {agreement.internalNotes && (
                                            <p className="rounded-lg border border-dashed bg-muted/30 px-3 py-2 text-xs text-muted-foreground">
                                                <span className="font-medium text-foreground">
                                                    Internal notes:
                                                </span>{' '}
                                                {agreement.internalNotes}
                                            </p>
                                        )}

                                        {agreement.documents.length > 0 && (
                                            <div className="flex flex-wrap gap-2">
                                                {agreement.documents.map(
                                                    (document) => (
                                                        <a
                                                            key={document.id}
                                                            href={
                                                                document.downloadUrl
                                                            }
                                                            className="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-medium underline-offset-4 hover:bg-muted hover:underline"
                                                        >
                                                            <Paperclip
                                                                className="size-3.5"
                                                                aria-hidden="true"
                                                            />
                                                            {document.fileName}
                                                        </a>
                                                    ),
                                                )}
                                            </div>
                                        )}
                                    </div>

                                    <div className="space-y-3 border-t pt-3">
                                        <div className="flex flex-wrap gap-2">
                                            {permissions.canManageInvestorAgreements && (
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    size="sm"
                                                    onClick={() =>
                                                        openEdit(agreement)
                                                    }
                                                >
                                                    <Pencil
                                                        className="size-3.5"
                                                        aria-hidden="true"
                                                    />
                                                    Edit terms
                                                </Button>
                                            )}
                                            {currentTeamSlug && (
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    size="sm"
                                                    onClick={() =>
                                                        setQaAgreementId(
                                                            agreement.id,
                                                        )
                                                    }
                                                >
                                                    <MessageSquare
                                                        className="size-3.5"
                                                        aria-hidden="true"
                                                    />
                                                    Questions (
                                                    {agreement.comments
                                                        ?.length ?? 0}
                                                    )
                                                </Button>
                                            )}
                                        </div>

                                        {permissions.canManageInvestorAgreements &&
                                            currentTeamSlug && (
                                                <Form
                                                    action={routes.investors.agreements.documentsStore(
                                                        currentTeamSlug,
                                                        agreement.id,
                                                    )}
                                                    method="post"
                                                    resetOnSuccess
                                                    className="grid gap-2 sm:grid-cols-[1fr_auto]"
                                                >
                                                    {({
                                                        errors,
                                                        processing,
                                                        progress,
                                                    }) => (
                                                        <>
                                                            <div className="grid gap-1">
                                                                <Label
                                                                    htmlFor={`doc-${agreement.id}`}
                                                                    className="text-xs text-muted-foreground"
                                                                >
                                                                    Attach or
                                                                    replace
                                                                    agreement
                                                                    document
                                                                </Label>
                                                                <Input
                                                                    id={`doc-${agreement.id}`}
                                                                    name="agreement_document"
                                                                    type="file"
                                                                    required
                                                                />
                                                                <InputError
                                                                    message={
                                                                        errors.agreement_document
                                                                    }
                                                                />
                                                                {progress && (
                                                                    <progress
                                                                        value={
                                                                            progress.percentage
                                                                        }
                                                                        max={
                                                                            100
                                                                        }
                                                                        className="h-1 w-full"
                                                                    />
                                                                )}
                                                            </div>
                                                            <div className="flex items-end">
                                                                <Button
                                                                    type="submit"
                                                                    variant="secondary"
                                                                    size="sm"
                                                                    disabled={
                                                                        processing
                                                                    }
                                                                    className="min-h-10 sm:min-h-9"
                                                                >
                                                                    <FileUp
                                                                        className="size-4"
                                                                        aria-hidden="true"
                                                                    />
                                                                    Upload
                                                                </Button>
                                                            </div>
                                                        </>
                                                    )}
                                                </Form>
                                            )}
                                    </div>
                                </article>
                            );
                        })}
                    </div>
                ) : (
                    <EmptyState
                        icon={Handshake}
                        title={
                            agreements.length
                                ? 'No agreements match this filter'
                                : 'No investor agreements created yet'
                        }
                        description={
                            agreements.length
                                ? 'Switch filters to view other investor agreements.'
                                : 'Create your first agreement or invite an investor member to get started.'
                        }
                    />
                )}
            </section>

            {permissions.canManageApprovalRequests && currentTeamSlug && (
                <SlideOverForm
                    open={rulesOpen}
                    onOpenChange={setRulesOpen}
                    title="Approval rules"
                    description="Configure automatic approval thresholds and category requirements across your farm."
                >
                    <Form
                        key={settingsKey}
                        action={routes.investors.approvalSettingsUpdate(
                            currentTeamSlug,
                        )}
                        method="patch"
                        onSuccess={() => {
                            setSettingsKey((current) => current + 1);
                            setRulesOpen(false);
                        }}
                        className="grid gap-4"
                    >
                        {({ errors, processing }) => (
                            <>
                                <div className="grid gap-4 sm:grid-cols-2">
                                    <div className="grid gap-2">
                                        <Label htmlFor="approval-currency">
                                            Currency
                                        </Label>
                                        <Input
                                            id="approval-currency"
                                            name="currency"
                                            defaultValue={
                                                approvalSettings.currency
                                            }
                                            maxLength={3}
                                        />
                                        <InputError message={errors.currency} />
                                    </div>
                                    <div className="grid gap-2">
                                        <Label htmlFor="approval-threshold">
                                            Expense threshold
                                        </Label>
                                        <Input
                                            id="approval-threshold"
                                            name="threshold_amount"
                                            defaultValue={
                                                approvalSettings.expenseThreshold
                                            }
                                            inputMode="decimal"
                                            required
                                        />
                                        <InputError
                                            message={errors.threshold_amount}
                                        />
                                    </div>
                                </div>

                                <div className="grid gap-2">
                                    <Label>Required expense categories</Label>
                                    <div className="grid gap-2 sm:grid-cols-2">
                                        {categories.map((category) => (
                                            <label
                                                key={category.id}
                                                className="flex items-center gap-2 rounded-lg border px-3 py-2 text-sm"
                                            >
                                                <input
                                                    type="checkbox"
                                                    name="required_expense_category_ids[]"
                                                    value={category.id}
                                                    defaultChecked={requiredCategoryIds.includes(
                                                        String(category.id),
                                                    )}
                                                />
                                                <span>{category.name}</span>
                                            </label>
                                        ))}
                                    </div>
                                    <InputError
                                        message={
                                            errors.required_expense_category_ids
                                        }
                                    />
                                </div>

                                <div className="grid gap-2">
                                    <Label htmlFor="approval-reason">
                                        Reason for change
                                    </Label>
                                    <Input id="approval-reason" name="reason" />
                                    <InputError message={errors.reason} />
                                </div>

                                <Button
                                    type="submit"
                                    disabled={processing}
                                    className="min-h-11"
                                >
                                    Save rules
                                </Button>
                            </>
                        )}
                    </Form>
                </SlideOverForm>
            )}

            {permissions.canManageInvestorAgreements && currentTeamSlug && (
                <SlideOverForm
                    open={createOpen}
                    onOpenChange={setCreateOpen}
                    wide
                    title="Create investor agreement"
                    description="Define investor scope, capital commitment, recovery rule, profit share, and private document."
                >
                    {investors.length > 0 && farms.length > 0 ? (
                        <Form
                            key={formKey}
                            action={routes.investors.agreements.store(
                                currentTeamSlug,
                            )}
                            method="post"
                            onSuccess={() => {
                                setFormKey((current) => current + 1);
                                setCreateOpen(false);
                            }}
                            className="grid gap-4 sm:grid-cols-2"
                        >
                            {({ errors, processing, progress }) => (
                                <>
                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-investor">
                                            Investor
                                        </Label>
                                        <select
                                            id="agreement-investor"
                                            name="investor_id"
                                            className="h-10 rounded-md border bg-background px-3 text-sm"
                                            required
                                        >
                                            {investors.map((investor) => (
                                                <option
                                                    key={investor.id}
                                                    value={investor.id}
                                                >
                                                    {investor.name} (
                                                    {investor.email})
                                                </option>
                                            ))}
                                        </select>
                                        <InputError
                                            message={errors.investor_id}
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-farm">
                                            Farm
                                        </Label>
                                        <select
                                            id="agreement-farm"
                                            value={agreementFarmId}
                                            onChange={(event) => {
                                                setAgreementFarmId(
                                                    event.target.value,
                                                );
                                                setAgreementCycleId('');
                                            }}
                                            name="farm_id"
                                            className="h-10 rounded-md border bg-background px-3 text-sm"
                                            required
                                        >
                                            {farms.map((farm) => (
                                                <option
                                                    key={farm.id}
                                                    value={String(farm.id)}
                                                >
                                                    {farm.name}
                                                </option>
                                            ))}
                                        </select>
                                        <InputError message={errors.farm_id} />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-cycle">
                                            Production cycle
                                        </Label>
                                        <select
                                            id="agreement-cycle"
                                            value={agreementCycleId}
                                            onChange={(event) =>
                                                setAgreementCycleId(
                                                    event.target.value,
                                                )
                                            }
                                            name="production_cycle_id"
                                            className="h-10 rounded-md border bg-background px-3 text-sm"
                                        >
                                            <option value="">
                                                Farm-level (all cycles)
                                            </option>
                                            {(
                                                selectedFarm?.productionCycles ??
                                                []
                                            ).map((cycle) => (
                                                <option
                                                    key={cycle.id}
                                                    value={String(cycle.id)}
                                                >
                                                    {cycle.name}
                                                </option>
                                            ))}
                                        </select>
                                        <InputError
                                            message={errors.production_cycle_id}
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-status">
                                            Status
                                        </Label>
                                        <select
                                            id="agreement-status"
                                            value={agreementStatus}
                                            onChange={(event) =>
                                                setAgreementStatus(
                                                    event.target.value,
                                                )
                                            }
                                            name="status"
                                            className="h-10 rounded-md border bg-background px-3 text-sm"
                                        >
                                            {options.agreementStatuses.map(
                                                (option) => (
                                                    <option
                                                        key={option.value}
                                                        value={option.value}
                                                    >
                                                        {option.label}
                                                    </option>
                                                ),
                                            )}
                                        </select>
                                        <InputError message={errors.status} />
                                    </div>

                                    <div className="grid gap-2 sm:col-span-2">
                                        <Label htmlFor="agreement-title">
                                            Title
                                        </Label>
                                        <Input
                                            id="agreement-title"
                                            name="title"
                                            required
                                        />
                                        <InputError message={errors.title} />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-currency">
                                            Currency
                                        </Label>
                                        <Input
                                            id="agreement-currency"
                                            name="currency"
                                            defaultValue={
                                                approvalSettings.currency
                                            }
                                            maxLength={3}
                                        />
                                        <InputError message={errors.currency} />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-capital-rule">
                                            Recovery rule
                                        </Label>
                                        <select
                                            id="agreement-capital-rule"
                                            value={capitalRecoveryRule}
                                            onChange={(event) =>
                                                setCapitalRecoveryRule(
                                                    event.target.value,
                                                )
                                            }
                                            name="capital_recovery_rule"
                                            className="h-10 rounded-md border bg-background px-3 text-sm"
                                        >
                                            {options.capitalRecoveryRules.map(
                                                (option) => (
                                                    <option
                                                        key={option.value}
                                                        value={option.value}
                                                    >
                                                        {option.label}
                                                    </option>
                                                ),
                                            )}
                                        </select>
                                        <InputError
                                            message={
                                                errors.capital_recovery_rule
                                            }
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-committed">
                                            Committed amount
                                        </Label>
                                        <Input
                                            id="agreement-committed"
                                            name="amount_committed"
                                            inputMode="decimal"
                                            required
                                        />
                                        <InputError
                                            message={errors.amount_committed}
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-funded">
                                            Funded amount
                                        </Label>
                                        <Input
                                            id="agreement-funded"
                                            name="amount_funded"
                                            inputMode="decimal"
                                        />
                                        <InputError
                                            message={errors.amount_funded}
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-investor-share">
                                            Investor share %
                                        </Label>
                                        <Input
                                            id="agreement-investor-share"
                                            name="investor_profit_share_percentage"
                                            type="number"
                                            value={createInvestorShare}
                                            min={0}
                                            max={100}
                                            required
                                            onChange={(event) =>
                                                updateCreateInvestorShare(
                                                    event.target.value,
                                                )
                                            }
                                        />
                                        <InputError
                                            message={
                                                errors.investor_profit_share_percentage
                                            }
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-farm-share">
                                            Farm share %
                                        </Label>
                                        <Input
                                            id="agreement-farm-share"
                                            value={createFarmShare}
                                            onChange={(event) =>
                                                setCreateFarmShare(
                                                    Number(
                                                        event.target.value,
                                                    ) || 0,
                                                )
                                            }
                                            name="farm_profit_share_percentage"
                                            type="number"
                                            min={0}
                                            max={100}
                                            required
                                        />
                                        <InputError
                                            message={
                                                errors.farm_profit_share_percentage
                                            }
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-starts">
                                            Starts on
                                        </Label>
                                        <Input
                                            id="agreement-starts"
                                            name="starts_on"
                                            type="date"
                                        />
                                        <InputError
                                            message={errors.starts_on}
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="agreement-ends">
                                            Ends on
                                        </Label>
                                        <Input
                                            id="agreement-ends"
                                            name="ends_on"
                                            type="date"
                                        />
                                        <InputError message={errors.ends_on} />
                                    </div>

                                    <div className="grid gap-2 sm:col-span-2">
                                        <Label htmlFor="agreement-funding-model">
                                            Funding arrangement
                                        </Label>
                                        <Input
                                            id="agreement-funding-model"
                                            name="funding_model"
                                            placeholder="e.g. Phased tranche releases per milestone"
                                        />
                                        <InputError
                                            message={errors.funding_model}
                                        />
                                    </div>

                                    <div className="grid gap-2 sm:col-span-2">
                                        <Label htmlFor="agreement-responsibilities">
                                            Role responsibilities
                                        </Label>
                                        <textarea
                                            id="agreement-responsibilities"
                                            name="role_responsibilities"
                                            rows={2}
                                            className="w-full rounded-md border bg-background px-3 py-2 text-sm"
                                        />
                                        <InputError
                                            message={
                                                errors.role_responsibilities
                                            }
                                        />
                                    </div>

                                    <div className="grid gap-2 sm:col-span-2">
                                        <Label htmlFor="agreement-public-notes">
                                            Public notes (visible to investor)
                                        </Label>
                                        <textarea
                                            id="agreement-public-notes"
                                            name="public_notes"
                                            rows={2}
                                            className="w-full rounded-md border bg-background px-3 py-2 text-sm"
                                        />
                                        <InputError
                                            message={errors.public_notes}
                                        />
                                    </div>

                                    <div className="grid gap-2 sm:col-span-2">
                                        <Label htmlFor="agreement-internal-notes">
                                            Internal notes (farm team only)
                                        </Label>
                                        <textarea
                                            id="agreement-internal-notes"
                                            name="internal_notes"
                                            rows={2}
                                            className="w-full rounded-md border bg-background px-3 py-2 text-sm"
                                        />
                                        <InputError
                                            message={errors.internal_notes}
                                        />
                                    </div>

                                    <div className="grid gap-2 sm:col-span-2">
                                        <Label htmlFor="agreement-document">
                                            Agreement document
                                        </Label>
                                        <Input
                                            id="agreement-document"
                                            name="agreement_document"
                                            type="file"
                                        />
                                        <InputError
                                            message={errors.agreement_document}
                                        />
                                        {progress && (
                                            <progress
                                                value={progress.percentage}
                                                max={100}
                                                className="h-1 w-full"
                                            />
                                        )}
                                    </div>

                                    <div className="sm:col-span-2">
                                        <Button
                                            type="submit"
                                            disabled={processing}
                                            className="min-h-11 w-full"
                                        >
                                            Create agreement
                                        </Button>
                                    </div>
                                </>
                            )}
                        </Form>
                    ) : (
                        <p className="text-sm text-muted-foreground">
                            Invite an investor role member and create a farm
                            before adding agreements.
                        </p>
                    )}
                </SlideOverForm>
            )}

            {permissions.canManageInvestorAgreements &&
                currentTeamSlug &&
                editingAgreement && (
                    <SlideOverForm
                        open={editingAgreement !== null}
                        onOpenChange={(open) => {
                            if (!open) {
                                setEditingAgreement(null);
                            }
                        }}
                        wide
                        title="Edit agreement"
                        description={`${editingAgreement.investorName} · ${editingAgreement.farmName}`}
                    >
                        <Form
                            key={`edit-${editingAgreement.id}-${editFormKey}`}
                            action={routes.investors.agreements.update(
                                currentTeamSlug,
                                editingAgreement.id,
                            )}
                            method="patch"
                            onSuccess={() => setEditingAgreement(null)}
                            className="grid gap-4 sm:grid-cols-2"
                        >
                            {({ errors, processing }) => (
                                <>
                                    <div className="grid gap-2">
                                        <Label htmlFor="edit-agreement-status">
                                            Status
                                        </Label>
                                        <select
                                            id="edit-agreement-status"
                                            value={editStatus}
                                            onChange={(event) =>
                                                setEditStatus(
                                                    event.target.value,
                                                )
                                            }
                                            name="status"
                                            className="h-10 rounded-md border bg-background px-3 text-sm"
                                        >
                                            {options.agreementStatuses.map(
                                                (option) => (
                                                    <option
                                                        key={option.value}
                                                        value={option.value}
                                                    >
                                                        {option.label}
                                                    </option>
                                                ),
                                            )}
                                        </select>
                                        <InputError message={errors.status} />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="edit-agreement-cycle">
                                            Production cycle
                                        </Label>
                                        <select
                                            id="edit-agreement-cycle"
                                            value={editCycleId}
                                            onChange={(event) =>
                                                setEditCycleId(
                                                    event.target.value,
                                                )
                                            }
                                            name="production_cycle_id"
                                            className="h-10 rounded-md border bg-background px-3 text-sm"
                                        >
                                            <option value="">
                                                Farm-level (all cycles)
                                            </option>
                                            {editFarmCycles.map((cycle) => (
                                                <option
                                                    key={cycle.id}
                                                    value={String(cycle.id)}
                                                >
                                                    {cycle.name}
                                                </option>
                                            ))}
                                        </select>
                                        <InputError
                                            message={errors.production_cycle_id}
                                        />
                                    </div>

                                    <div className="grid gap-2 sm:col-span-2">
                                        <Label htmlFor="edit-agreement-title">
                                            Title
                                        </Label>
                                        <Input
                                            id="edit-agreement-title"
                                            name="title"
                                            defaultValue={
                                                editingAgreement.title
                                            }
                                            required
                                        />
                                        <InputError message={errors.title} />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="edit-agreement-currency">
                                            Currency
                                        </Label>
                                        <Input
                                            id="edit-agreement-currency"
                                            name="currency"
                                            defaultValue={
                                                editingAgreement.currency
                                            }
                                            maxLength={3}
                                        />
                                        <InputError message={errors.currency} />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="edit-agreement-recovery">
                                            Recovery rule
                                        </Label>
                                        <select
                                            id="edit-agreement-recovery"
                                            value={editCapitalRule}
                                            onChange={(event) =>
                                                setEditCapitalRule(
                                                    event.target.value,
                                                )
                                            }
                                            name="capital_recovery_rule"
                                            className="h-10 rounded-md border bg-background px-3 text-sm"
                                        >
                                            {options.capitalRecoveryRules.map(
                                                (option) => (
                                                    <option
                                                        key={option.value}
                                                        value={option.value}
                                                    >
                                                        {option.label}
                                                    </option>
                                                ),
                                            )}
                                        </select>
                                        <InputError
                                            message={
                                                errors.capital_recovery_rule
                                            }
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="edit-agreement-committed">
                                            Committed amount
                                        </Label>
                                        <Input
                                            id="edit-agreement-committed"
                                            name="amount_committed"
                                            defaultValue={
                                                editingAgreement.amountCommitted
                                            }
                                            inputMode="decimal"
                                            required
                                        />
                                        <InputError
                                            message={errors.amount_committed}
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="edit-agreement-funded">
                                            Funded amount
                                        </Label>
                                        <Input
                                            id="edit-agreement-funded"
                                            name="amount_funded"
                                            defaultValue={
                                                editingAgreement.amountFunded
                                            }
                                            inputMode="decimal"
                                        />
                                        <InputError
                                            message={errors.amount_funded}
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="edit-investor-share">
                                            Investor share %
                                        </Label>
                                        <Input
                                            id="edit-investor-share"
                                            name="investor_profit_share_percentage"
                                            type="number"
                                            value={editInvestorShare}
                                            min={0}
                                            max={100}
                                            required
                                            onChange={(event) =>
                                                updateEditInvestorShare(
                                                    event.target.value,
                                                )
                                            }
                                        />
                                        <InputError
                                            message={
                                                errors.investor_profit_share_percentage
                                            }
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="edit-farm-share">
                                            Farm share %
                                        </Label>
                                        <Input
                                            id="edit-farm-share"
                                            value={editFarmShare}
                                            onChange={(event) =>
                                                setEditFarmShare(
                                                    Number(
                                                        event.target.value,
                                                    ) || 0,
                                                )
                                            }
                                            name="farm_profit_share_percentage"
                                            type="number"
                                            min={0}
                                            max={100}
                                            required
                                        />
                                        <InputError
                                            message={
                                                errors.farm_profit_share_percentage
                                            }
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="edit-starts">
                                            Starts on
                                        </Label>
                                        <Input
                                            id="edit-starts"
                                            name="starts_on"
                                            defaultValue={
                                                editingAgreement.startsOn ?? ''
                                            }
                                            type="date"
                                        />
                                        <InputError
                                            message={errors.starts_on}
                                        />
                                    </div>

                                    <div className="grid gap-2">
                                        <Label htmlFor="edit-ends">
                                            Ends on
                                        </Label>
                                        <Input
                                            id="edit-ends"
                                            name="ends_on"
                                            defaultValue={
                                                editingAgreement.endsOn ?? ''
                                            }
                                            type="date"
                                        />
                                        <InputError message={errors.ends_on} />
                                    </div>

                                    <div className="grid gap-2 sm:col-span-2">
                                        <Label htmlFor="edit-funding-model">
                                            Funding arrangement
                                        </Label>
                                        <Input
                                            id="edit-funding-model"
                                            name="funding_model"
                                            defaultValue={
                                                editingAgreement.fundingModel ??
                                                ''
                                            }
                                        />
                                        <InputError
                                            message={errors.funding_model}
                                        />
                                    </div>

                                    <div className="grid gap-2 sm:col-span-2">
                                        <Label htmlFor="edit-responsibilities">
                                            Role responsibilities
                                        </Label>
                                        <textarea
                                            id="edit-responsibilities"
                                            name="role_responsibilities"
                                            defaultValue={
                                                editingAgreement.roleResponsibilities ??
                                                ''
                                            }
                                            rows={2}
                                            className="w-full rounded-md border bg-background px-3 py-2 text-sm"
                                        />
                                        <InputError
                                            message={
                                                errors.role_responsibilities
                                            }
                                        />
                                    </div>

                                    <div className="grid gap-2 sm:col-span-2">
                                        <Label htmlFor="edit-public-notes">
                                            Public notes (visible to investor)
                                        </Label>
                                        <textarea
                                            id="edit-public-notes"
                                            name="public_notes"
                                            defaultValue={
                                                editingAgreement.publicNotes ??
                                                ''
                                            }
                                            rows={2}
                                            className="w-full rounded-md border bg-background px-3 py-2 text-sm"
                                        />
                                        <InputError
                                            message={errors.public_notes}
                                        />
                                    </div>

                                    <div className="grid gap-2 sm:col-span-2">
                                        <Label htmlFor="edit-internal-notes">
                                            Internal notes (farm team only)
                                        </Label>
                                        <textarea
                                            id="edit-internal-notes"
                                            name="internal_notes"
                                            defaultValue={
                                                editingAgreement.internalNotes ??
                                                ''
                                            }
                                            rows={2}
                                            className="w-full rounded-md border bg-background px-3 py-2 text-sm"
                                        />
                                        <InputError
                                            message={errors.internal_notes}
                                        />
                                    </div>

                                    <div className="sm:col-span-2">
                                        <Button
                                            type="submit"
                                            disabled={processing}
                                            className="min-h-11 w-full"
                                        >
                                            Save agreement changes
                                        </Button>
                                    </div>
                                </>
                            )}
                        </Form>
                    </SlideOverForm>
                )}

            {qaAgreement && currentTeamSlug && (
                <SlideOverForm
                    open={qaAgreement !== null}
                    onOpenChange={(open) => {
                        if (!open) {
                            setQaAgreementId(null);
                        }
                    }}
                    wide
                    title="Investor Q&A"
                    description={`${qaAgreement.title} · ${qaAgreement.investorName}`}
                >
                    <div className="space-y-5">
                        <Form
                            action={routes.investorComments.store(
                                currentTeamSlug,
                                qaAgreement.id,
                            )}
                            method="post"
                            resetOnSuccess
                            className="grid gap-3 rounded-xl border bg-muted/20 p-4"
                        >
                            {({ errors, processing }) => (
                                <>
                                    <div className="grid gap-1.5">
                                        <Label
                                            htmlFor={`farm-reply-${qaAgreement.id}`}
                                        >
                                            Reply to {qaAgreement.investorName}
                                        </Label>
                                        <textarea
                                            id={`farm-reply-${qaAgreement.id}`}
                                            name="body"
                                            rows={3}
                                            maxLength={2000}
                                            placeholder="Write a clear response visible in the investor portal..."
                                            className="w-full rounded-md border bg-background px-3 py-2 text-sm"
                                            required
                                        />
                                        <InputError message={errors.body} />
                                    </div>
                                    <div>
                                        <Button
                                            type="submit"
                                            disabled={processing}
                                            className="min-h-10"
                                        >
                                            <MessageSquare
                                                className="size-4"
                                                aria-hidden="true"
                                            />
                                            Send reply
                                        </Button>
                                    </div>
                                </>
                            )}
                        </Form>

                        {qaAgreement.comments &&
                        qaAgreement.comments.length > 0 ? (
                            <div className="space-y-3">
                                {qaAgreement.comments.map((comment) => (
                                    <div
                                        key={comment.id}
                                        className="rounded-xl border bg-card p-3.5 text-sm"
                                    >
                                        <div className="flex flex-wrap items-center justify-between gap-2">
                                            <div className="flex flex-wrap items-center gap-2">
                                                <span className="font-semibold">
                                                    {comment.authorName}
                                                </span>
                                                <Badge
                                                    variant="outline"
                                                    className={
                                                        comment.isInvestor ===
                                                        false
                                                            ? 'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-800/60 dark:bg-emerald-950/60 dark:text-emerald-200'
                                                            : undefined
                                                    }
                                                >
                                                    {comment.isInvestor ===
                                                    false
                                                        ? 'Farm team'
                                                        : 'Investor'}
                                                </Badge>
                                                <Badge variant="secondary">
                                                    {comment.subjectLabel}
                                                </Badge>
                                            </div>
                                            {comment.createdAt && (
                                                <DateDisplay
                                                    value={comment.createdAt}
                                                    className="text-xs text-muted-foreground"
                                                />
                                            )}
                                        </div>
                                        <p className="mt-2 break-words whitespace-pre-wrap">
                                            {comment.body}
                                        </p>
                                    </div>
                                ))}
                            </div>
                        ) : (
                            <p className="rounded-xl border border-dashed p-5 text-sm text-muted-foreground">
                                No questions or replies recorded for this
                                agreement yet.
                            </p>
                        )}
                    </div>
                </SlideOverForm>
            )}

            {currentTeam && inviteContext && (
                <InviteInvestorModal
                    open={inviteOpen}
                    onOpenChange={setInviteOpen}
                    team={currentTeam}
                    availableRoles={inviteContext.availableRoles}
                    phoneLoginEnabled={inviteContext.phoneLoginEnabled}
                    callingCode={inviteContext.callingCode}
                    phoneCountries={inviteContext.phoneCountries}
                    defaultRole="investor"
                />
            )}
        </div>
    );
}
