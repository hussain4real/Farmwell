import { Form, Head, Link, router, setLayoutProps } from '@inertiajs/react';
import { ArrowRight, ChevronDown, Mail, Plus, X } from 'lucide-react';
import { useEffect, useState } from 'react';
import { toast } from 'sonner';
import { UpgradePromptCard } from '@/components/billing/UpgradePromptCard';
import { Heading } from '@/components/common/Heading';
import { InputError } from '@/components/common/InputError';
import { CancelInvitationModal } from '@/components/teams/CancelInvitationModal';
import { DeleteTeamModal } from '@/components/teams/DeleteTeamModal';
import { InviteMemberModal } from '@/components/teams/InviteMemberModal';
import { RemoveMemberModal } from '@/components/teams/RemoveMemberModal';
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import {
    Tooltip,
    TooltipContent,
    TooltipProvider,
    TooltipTrigger,
} from '@/components/ui/tooltip';
import { useInitials } from '@/hooks/useInitials';
import { routes } from '@/routes';
import type {
    RoleOption,
    Team,
    TeamInvitation,
    TeamMember,
    TeamPermissions,
    WorkspacePlanSummary,
} from '@/types';

type TeamsEditProps = {
    team: Team;
    members: TeamMember[];
    invitations: TeamInvitation[];
    permissions: TeamPermissions;
    plan?: WorkspacePlanSummary;
    canAddMember?: boolean;
    usedSeatCount?: number;
    investorMode: boolean;
    dailyRemindersEnabled: boolean;
    availableRoles: RoleOption[];
    phoneLoginEnabled: boolean;
    callingCode: string | null;
    phoneCountries: Record<string, string> | null;
};

export default function TeamsEdit({
    team,
    members,
    invitations,
    permissions,
    plan,
    canAddMember = true,
    usedSeatCount,
    investorMode,
    dailyRemindersEnabled,
    availableRoles,
    phoneLoginEnabled,
    callingCode,
    phoneCountries,
}: TeamsEditProps) {
    const { getInitials } = useInitials();
    const [inviteDialogOpen, setInviteDialogOpen] = useState(false);
    const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
    const [removeMemberDialogOpen, setRemoveMemberDialogOpen] = useState(false);
    const [memberToRemove, setMemberToRemove] = useState<TeamMember | null>(
        null,
    );
    const [cancelInvitationDialogOpen, setCancelInvitationDialogOpen] =
        useState(false);
    const [invitationToCancel, setInvitationToCancel] =
        useState<TeamInvitation | null>(null);
    const [togglingInvestorMode, setTogglingInvestorMode] = useState(false);
    const [togglingDailyReminders, setTogglingDailyReminders] = useState(false);

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Teams',
                    href: routes.teams.index(),
                },
                {
                    title: team.name,
                    href: routes.teams.edit(team.slug),
                },
            ],
        });
    }, [team.name, team.slug]);

    const pageTitle = permissions.canUpdateTeam
        ? `Edit ${team.name}`
        : `View ${team.name}`;

    const updateMemberRole = (member: TeamMember, newRole: string) => {
        router.patch(
            routes.teams.members.update(team.slug, member.id),
            { role: newRole },
            { preserveScroll: true },
        );
    };

    const toggleInvestorMode = () => {
        setTogglingInvestorMode(true);
        router.patch(
            routes.teams.settings.update(
                team.slug,
                'workspace',
                'investor_mode',
            ),
            {
                value: { enabled: !investorMode },
                reason: !investorMode
                    ? 'Enabled investor transparency mode'
                    : 'Switched to standalone farm mode',
            },
            {
                preserveScroll: true,
                onFinish: () => setTogglingInvestorMode(false),
            },
        );
    };

    const toggleDailyReminders = () => {
        setTogglingDailyReminders(true);
        router.patch(
            routes.teams.settings.update(
                team.slug,
                'operations',
                'daily_reminders',
            ),
            {
                value: { enabled: !dailyRemindersEnabled },
                reason: !dailyRemindersEnabled
                    ? 'Enabled daily farm operational reminders'
                    : 'Paused daily farm operational reminders',
            },
            {
                preserveScroll: true,
                onFinish: () => setTogglingDailyReminders(false),
            },
        );
    };

    const copyInvitationLink = async (url: string | null | undefined) => {
        if (!url) {
            return;
        }

        try {
            await navigator.clipboard.writeText(url);
            toast.success('Invitation link copied.');
        } catch {
            toast.error(
                'Could not copy the link. Select the link to copy it manually.',
            );
        }
    };

    return (
        <div className="flex flex-col space-y-10">
            <Head title={pageTitle} />
            <h1 className="sr-only">{pageTitle}</h1>

            {permissions.canUpdateTeam ? (
                <div className="space-y-6">
                    <Heading
                        variant="small"
                        title="Team settings"
                        description="Update your team name and settings"
                    />

                    <Form
                        key={team.name}
                        action={routes.teams.update(team.slug)}
                        method="patch"
                        className="space-y-6"
                    >
                        {({ errors, processing }) => (
                            <>
                                <div className="grid gap-2">
                                    <Label htmlFor="team-name">Team name</Label>
                                    <Input
                                        id="team-name"
                                        name="name"
                                        data-test="team-name-input"
                                        defaultValue={team.name}
                                        required
                                    />
                                    <InputError message={errors.name} />
                                </div>

                                <div className="flex items-center gap-4">
                                    <Button
                                        type="submit"
                                        data-test="team-save-button"
                                        disabled={processing}
                                    >
                                        {processing && <Spinner />}
                                        Save
                                    </Button>
                                </div>
                            </>
                        )}
                    </Form>
                </div>
            ) : (
                <div className="space-y-6">
                    <Heading variant="small" title={team.name} />
                </div>
            )}

            {plan && (
                <div
                    className="space-y-3 rounded-xl border p-5"
                    data-test="workspace-plan-card"
                >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                            <h3 className="text-base font-medium">
                                Workspace Plan
                            </h3>
                            <Badge
                                variant="outline"
                                data-test="workspace-plan-badge"
                            >
                                {plan.label}
                            </Badge>
                        </div>
                        <div className="flex flex-wrap items-center gap-3">
                            {plan.maxMembers !== null && (
                                <span className="text-xs text-muted-foreground">
                                    {usedSeatCount ?? members.length} of{' '}
                                    {plan.maxMembers} member seats used
                                </span>
                            )}
                            {permissions.canManageSettings && (
                                <Link
                                    href={routes.billing.show(team.slug)}
                                    className="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
                                >
                                    Manage plan &amp; billing
                                    <ArrowRight
                                        className="size-3.5"
                                        aria-hidden="true"
                                    />
                                </Link>
                            )}
                        </div>
                    </div>
                    <p className="text-sm text-muted-foreground">
                        {plan.description}
                    </p>
                </div>
            )}

            {permissions.canManageSettings && (
                <div className="space-y-4 rounded-xl border p-5">
                    <div className="flex flex-wrap items-center justify-between gap-4">
                        <div className="space-y-1">
                            <div className="flex flex-wrap items-center gap-2">
                                <h3 className="text-base font-medium">
                                    Investor Transparency Mode
                                </h3>
                                <Badge
                                    variant={
                                        investorMode ? 'default' : 'secondary'
                                    }
                                >
                                    {investorMode
                                        ? 'Enabled'
                                        : 'Standalone Farm Mode'}
                                </Badge>
                            </div>
                            <p className="text-sm text-muted-foreground">
                                {investorMode
                                    ? 'Investor agreements, approvals, and investor-safe visibility fields are shown across the workspace.'
                                    : 'Optimized for standalone farmers. Enable this if you raise external farm capital and need investor approvals and statements.'}
                            </p>
                            {plan && !plan.allowsInvestorMode && (
                                <p className="text-xs text-muted-foreground">
                                    Requires Investor / Pilot plan.{' '}
                                    <Link
                                        href={routes.billing.show(team.slug)}
                                        className="font-medium text-primary underline underline-offset-4"
                                    >
                                        View plans &amp; billing
                                    </Link>
                                </p>
                            )}
                        </div>
                        <Button
                            type="button"
                            variant="outline"
                            data-test="toggle-investor-mode"
                            disabled={
                                togglingInvestorMode ||
                                (!investorMode &&
                                    plan?.allowsInvestorMode === false)
                            }
                            onClick={toggleInvestorMode}
                        >
                            {investorMode
                                ? 'Switch to Standalone Mode'
                                : 'Enable Investor Mode'}
                        </Button>
                    </div>
                </div>
            )}

            {permissions.canManageSettings && (
                <div className="space-y-4 rounded-xl border p-5">
                    <div className="flex flex-wrap items-center justify-between gap-4">
                        <div className="space-y-1">
                            <div className="flex flex-wrap items-center gap-2">
                                <h3 className="text-base font-medium">
                                    Daily Farm Alert Emails
                                </h3>
                                <Badge
                                    variant={
                                        dailyRemindersEnabled
                                            ? 'default'
                                            : 'secondary'
                                    }
                                >
                                    {dailyRemindersEnabled
                                        ? 'Enabled'
                                        : 'Paused'}
                                </Badge>
                            </div>
                            <p className="text-sm text-muted-foreground">
                                {dailyRemindersEnabled
                                    ? 'Owners, admins, and operators receive a morning email digest when vaccinations, withdrawal periods, low stock, or water-quality alerts need attention.'
                                    : 'Morning operational email reminders are currently paused for this team.'}
                            </p>
                        </div>
                        <Button
                            type="button"
                            variant="outline"
                            data-test="toggle-daily-reminders"
                            className="min-h-11 w-full sm:min-h-9 sm:w-auto"
                            disabled={togglingDailyReminders}
                            onClick={toggleDailyReminders}
                        >
                            {dailyRemindersEnabled
                                ? 'Pause Daily Alerts'
                                : 'Enable Daily Alerts'}
                        </Button>
                    </div>
                </div>
            )}

            <div className="space-y-6">
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <Heading
                        variant="small"
                        title="Team members"
                        description={
                            permissions.canCreateInvitation
                                ? 'Manage who belongs to this team'
                                : ''
                        }
                    />

                    {permissions.canCreateInvitation && (
                        <Button
                            type="button"
                            size="sm"
                            data-test="invite-member-button"
                            disabled={!canAddMember}
                            onClick={() => setInviteDialogOpen(true)}
                        >
                            <Plus className="size-4" aria-hidden="true" />
                            Invite member
                        </Button>
                    )}
                </div>

                {!canAddMember && plan?.maxMembers !== null && (
                    <UpgradePromptCard
                        title={`Member seat limit reached (${plan?.maxMembers} seats)`}
                        description="Upgrade your workspace plan to invite more farm supervisors, managers, and collaborators."
                        requiredPlan={plan?.key === 'pro' ? 'investor' : 'pro'}
                        teamSlug={team.slug}
                    />
                )}

                <TooltipProvider>
                    <div className="space-y-3">
                        {members.map((member) => (
                            <div
                                key={member.id}
                                data-test="member-row"
                                className="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-4"
                            >
                                <div className="flex items-center gap-3">
                                    <Avatar className="size-9">
                                        {member.avatar && (
                                            <AvatarImage
                                                src={member.avatar}
                                                alt={member.name}
                                            />
                                        )}
                                        <AvatarFallback>
                                            {getInitials(member.name)}
                                        </AvatarFallback>
                                    </Avatar>
                                    <div className="min-w-0">
                                        <div className="truncate font-medium">
                                            {member.name}
                                        </div>
                                        <div className="truncate text-sm text-muted-foreground">
                                            {member.email ?? 'Phone account'}
                                        </div>
                                    </div>
                                </div>

                                <div className="flex items-center gap-2">
                                    {member.role !== 'owner' &&
                                    permissions.canUpdateMember ? (
                                        <DropdownMenu>
                                            <DropdownMenuTrigger asChild>
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    size="sm"
                                                    data-test="member-role-trigger"
                                                >
                                                    {member.role_label}
                                                    <ChevronDown
                                                        className="ml-2 size-4 opacity-50"
                                                        aria-hidden="true"
                                                    />
                                                </Button>
                                            </DropdownMenuTrigger>
                                            <DropdownMenuContent align="end">
                                                {availableRoles.map((role) => (
                                                    <DropdownMenuItem
                                                        key={role.value}
                                                        data-test="member-role-option"
                                                        onSelect={() =>
                                                            updateMemberRole(
                                                                member,
                                                                role.value,
                                                            )
                                                        }
                                                    >
                                                        {role.label}
                                                    </DropdownMenuItem>
                                                ))}
                                            </DropdownMenuContent>
                                        </DropdownMenu>
                                    ) : (
                                        <Badge variant="secondary">
                                            {member.role_label}
                                        </Badge>
                                    )}

                                    {member.role !== 'owner' &&
                                        permissions.canRemoveMember && (
                                            <Tooltip>
                                                <TooltipTrigger asChild>
                                                    <Button
                                                        type="button"
                                                        data-test="member-remove-button"
                                                        aria-label={`Remove ${member.name}`}
                                                        variant="ghost"
                                                        size="sm"
                                                        onClick={() => {
                                                            setMemberToRemove(
                                                                member,
                                                            );
                                                            setRemoveMemberDialogOpen(
                                                                true,
                                                            );
                                                        }}
                                                    >
                                                        <X className="size-4" />
                                                    </Button>
                                                </TooltipTrigger>
                                                <TooltipContent>
                                                    <p>Remove member</p>
                                                </TooltipContent>
                                            </Tooltip>
                                        )}
                                </div>
                            </div>
                        ))}
                    </div>

                    {invitations.length > 0 && (
                        <div className="space-y-6">
                            <Heading
                                variant="small"
                                title="Pending invitations"
                                description="Invitations that haven't been accepted yet"
                            />

                            <div className="space-y-3">
                                {invitations.map((invitation) => (
                                    <div
                                        key={invitation.code}
                                        data-test="invitation-row"
                                        className="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-4"
                                    >
                                        <div className="flex items-center gap-4">
                                            <div className="flex size-10 items-center justify-center rounded-full bg-muted">
                                                <Mail
                                                    className="size-5 text-muted-foreground"
                                                    aria-hidden="true"
                                                />
                                            </div>
                                            <div>
                                                <div className="font-medium">
                                                    {invitation.email ??
                                                        invitation.phone}
                                                </div>
                                                <div className="text-sm text-muted-foreground">
                                                    {invitation.role_label}
                                                </div>
                                            </div>
                                        </div>

                                        {invitation.phone &&
                                            invitation.phone_url &&
                                            phoneLoginEnabled &&
                                            permissions.canCreateInvitation && (
                                                <div className="order-last grid w-full min-w-0 gap-1 sm:order-none sm:w-auto sm:flex-1">
                                                    <Label
                                                        htmlFor={`share-${invitation.code}`}
                                                    >
                                                        Invitation link
                                                    </Label>
                                                    <div className="flex gap-2">
                                                        <Input
                                                            id={`share-${invitation.code}`}
                                                            readOnly
                                                            value={
                                                                invitation.phone_url
                                                            }
                                                            onFocus={(e) =>
                                                                e.target.select()
                                                            }
                                                        />
                                                        <Button
                                                            type="button"
                                                            variant="outline"
                                                            className="shrink-0"
                                                            onClick={() => {
                                                                void copyInvitationLink(
                                                                    invitation.phone_url,
                                                                );
                                                            }}
                                                        >
                                                            Copy link
                                                        </Button>
                                                    </div>
                                                </div>
                                            )}

                                        {permissions.canCancelInvitation && (
                                            <Tooltip>
                                                <TooltipTrigger asChild>
                                                    <Button
                                                        type="button"
                                                        data-test="invitation-cancel-button"
                                                        aria-label="Cancel invitation"
                                                        variant="ghost"
                                                        size="sm"
                                                        onClick={() => {
                                                            setInvitationToCancel(
                                                                invitation,
                                                            );
                                                            setCancelInvitationDialogOpen(
                                                                true,
                                                            );
                                                        }}
                                                    >
                                                        <X className="size-4" />
                                                    </Button>
                                                </TooltipTrigger>
                                                <TooltipContent>
                                                    <p>Cancel invitation</p>
                                                </TooltipContent>
                                            </Tooltip>
                                        )}
                                    </div>
                                ))}
                            </div>
                        </div>
                    )}
                </TooltipProvider>
            </div>

            {permissions.canDeleteTeam && !team.isPersonal && (
                <div className="space-y-6">
                    <Heading
                        variant="small"
                        title="Delete team"
                        description="Permanently delete your team"
                    />
                    <div className="space-y-4 rounded-lg border border-red-100 bg-red-50 p-4 dark:border-red-200/10 dark:bg-red-700/10">
                        <div className="relative space-y-0.5 text-red-600 dark:text-red-100">
                            <p className="font-medium">Warning</p>
                            <p className="text-sm">
                                Please proceed with caution, this cannot be
                                undone.
                            </p>
                        </div>
                        <Button
                            type="button"
                            data-test="delete-team-button"
                            variant="destructive"
                            onClick={() => setDeleteDialogOpen(true)}
                        >
                            Delete team
                        </Button>
                    </div>
                </div>
            )}

            {permissions.canCreateInvitation && (
                <InviteMemberModal
                    team={team}
                    availableRoles={availableRoles}
                    phoneLoginEnabled={phoneLoginEnabled}
                    callingCode={callingCode}
                    phoneCountries={phoneCountries}
                    open={inviteDialogOpen}
                    onOpenChange={setInviteDialogOpen}
                />
            )}

            <RemoveMemberModal
                team={team}
                member={memberToRemove}
                open={removeMemberDialogOpen}
                onOpenChange={setRemoveMemberDialogOpen}
            />

            <CancelInvitationModal
                team={team}
                invitation={invitationToCancel}
                open={cancelInvitationDialogOpen}
                onOpenChange={setCancelInvitationDialogOpen}
            />

            {permissions.canDeleteTeam && !team.isPersonal && (
                <DeleteTeamModal
                    team={team}
                    open={deleteDialogOpen}
                    onOpenChange={setDeleteDialogOpen}
                />
            )}
        </div>
    );
}
