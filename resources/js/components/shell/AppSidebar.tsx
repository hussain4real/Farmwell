import { Link, usePage } from '@inertiajs/react';
import {
    BarChart3,
    ClipboardList,
    CreditCard,
    FileText,
    Handshake,
    HeartPulse,
    Landmark,
    LayoutGrid,
    ListTodo,
    MessageSquare,
    Package,
    PlusCircle,
    ShieldCheck,
    Sparkles,
    Sprout,
    Tractor,
} from 'lucide-react';
import { useMemo } from 'react';
import { AppLogo } from '@/components/common/AppLogo';
import {
    Sidebar,
    SidebarContent,
    SidebarFooter,
    SidebarGroup,
    SidebarHeader,
    SidebarMenu,
    SidebarMenuBadge,
    SidebarMenuButton,
    SidebarMenuItem,
    useSidebar,
} from '@/components/ui/sidebar';
import { useCurrentUrl } from '@/hooks/useCurrentUrl';
import { routes } from '@/routes';
import type { NavItem } from '@/types';
import { NavMain } from './NavMain';
import { NavUser } from './NavUser';
import { TeamSwitcher } from './TeamSwitcher';

export function AppSidebar() {
    const page = usePage();
    const { isCurrentUrl } = useCurrentUrl();
    const { setOpenMobile } = useSidebar();
    const {
        currentTeam,
        currentTeamPermissions,
        currentTeamFeatures,
        platformAccess,
        canManagePlatform,
        teams,
    } = page.props;

    const slug = currentTeam?.slug ?? '';
    const investorMode = currentTeamFeatures?.investorMode === true;
    const billing = currentTeamFeatures?.billing;
    const allowsAssistant =
        billing?.effectivePlan === 'starter' ||
        (billing?.canUseAssistant ??
            currentTeamFeatures?.plan?.allowsAssistant === true);

    const investorOnly =
        currentTeamPermissions?.canViewInvestorPortal === true &&
        currentTeamPermissions.canViewFarmOperations !== true &&
        currentTeamPermissions.canViewFinance !== true &&
        currentTeamPermissions.canViewInvestorAgreements !== true;

    const showBillingNav =
        Boolean(slug) &&
        currentTeamPermissions?.canManageSettings === true &&
        !platformAccess &&
        !investorOnly;

    const homeUrl = investorOnly
        ? routes.myInvestments.index()
        : slug
          ? routes.dashboard(slug)
          : routes.home();

    const mainNavItems = useMemo<NavItem[]>(() => {
        const investmentsNavItem: NavItem = {
            title: 'My Investments',
            href: routes.myInvestments.index(),
            icon: LayoutGrid,
        };

        if (platformAccess) {
            const accessSlug = platformAccess.team_slug;

            return [
                {
                    title: 'Dashboard',
                    href: routes.dashboard(accessSlug),
                    icon: LayoutGrid,
                },
                {
                    title: 'Farms',
                    href: routes.farms.index(accessSlug),
                    icon: Tractor,
                },
                {
                    title: 'Field Diary',
                    href: routes.fieldDiary.index(accessSlug),
                    icon: ClipboardList,
                },
                {
                    title: 'Inventory',
                    href: routes.inventory.index(accessSlug),
                    icon: Package,
                },
                {
                    title: 'Health & Vet',
                    href: routes.health.index(accessSlug),
                    icon: HeartPulse,
                },
                {
                    title: 'Finance',
                    href: routes.finance.index(accessSlug),
                    icon: Landmark,
                },
                {
                    title: 'Investors',
                    href: routes.investors.index(accessSlug),
                    icon: Handshake,
                },
                {
                    title: 'Approvals',
                    href: routes.investors.approvals.index(accessSlug),
                    icon: ShieldCheck,
                },
            ];
        }

        if (investorOnly) {
            const investorItems: NavItem[] = [
                investmentsNavItem,
                {
                    title: 'Investor Portal',
                    href: slug
                        ? routes.investorPortal.index(slug)
                        : routes.home(),
                    icon: Handshake,
                },
            ];

            if (allowsAssistant && slug) {
                investorItems.push({
                    title: 'AI Assistant',
                    href: routes.assistant.index(slug),
                    icon: Sparkles,
                });
            }

            return investorItems;
        }

        const items: NavItem[] = [
            {
                title: 'Dashboard',
                href: slug ? routes.dashboard(slug) : routes.home(),
                icon: LayoutGrid,
            },
        ];

        if (teams?.some((team) => team.role === 'investor')) {
            items.push(investmentsNavItem);
        }

        if (currentTeamPermissions?.canViewFarmOperations && slug) {
            items.push({
                title: 'Farms',
                href: routes.farms.index(slug),
                icon: Tractor,
            });
        }

        if (
            currentTeamPermissions?.canManageFarmOperations &&
            currentTeamFeatures?.canAddFarm !== false &&
            slug
        ) {
            items.push({
                title: 'Onboard Farm',
                href: routes.onboarding.index(slug),
                icon: PlusCircle,
            });
        }

        if (
            slug &&
            (currentTeamPermissions?.canViewFarmOperations ||
                currentTeamPermissions?.canManageFieldWork)
        ) {
            items.push(
                {
                    title: 'Field Diary',
                    href: routes.fieldDiary.index(slug),
                    icon: ClipboardList,
                },
                {
                    title: 'Tasks',
                    href: routes.farmTasks.index(slug),
                    icon: ListTodo,
                },
                {
                    title: 'Stock & Feed',
                    href: routes.inventory.index(slug),
                    icon: Package,
                },
                {
                    title: 'Health & Vaccines',
                    href: routes.health.index(slug),
                    icon: HeartPulse,
                },
            );
        }

        if (currentTeamPermissions?.canViewFarmOperations && slug) {
            items.push({
                title: 'WhatsApp Intake',
                href: routes.whatsappIntakes.index(slug),
                icon: MessageSquare,
            });
        }

        if (
            slug &&
            (currentTeamPermissions?.canViewFarmOperations ||
                currentTeamPermissions?.canViewFinance)
        ) {
            items.push({
                title: 'Harvests & Sales',
                href: routes.harvests.index(slug),
                icon: Sprout,
            });
        }

        if (currentTeamPermissions?.canViewFinance && slug) {
            items.push({
                title: 'Finance',
                href: routes.finance.index(slug),
                icon: Landmark,
            });
        }

        if (allowsAssistant && slug) {
            items.push({
                title: 'AI Assistant',
                href: routes.assistant.index(slug),
                icon: Sparkles,
            });
        }

        if (
            slug &&
            currentTeamFeatures?.plan?.allowsAiSummaries !== false &&
            (currentTeamPermissions?.canManageInvestorAgreements ||
                currentTeamPermissions?.canManageFarmOperations)
        ) {
            items.push({
                title: 'AI Summaries',
                href: routes.aiSummaries.index(slug),
                icon: FileText,
            });
        }

        if (
            slug &&
            investorMode &&
            currentTeamPermissions?.canViewInvestorAgreements
        ) {
            items.push({
                title: 'Investors',
                href: routes.investors.index(slug),
                icon: Handshake,
            });
        }

        if (
            slug &&
            investorMode &&
            currentTeamPermissions?.canViewApprovalRequests
        ) {
            items.push({
                title: 'Approvals',
                href: routes.investors.approvals.index(slug),
                icon: ShieldCheck,
            });
        }

        return items;
    }, [
        allowsAssistant,
        currentTeamFeatures?.canAddFarm,
        currentTeamFeatures?.plan?.allowsAiSummaries,
        currentTeamPermissions,
        investorMode,
        investorOnly,
        platformAccess,
        slug,
        teams,
    ]);

    const adminNavItems = useMemo<NavItem[]>(
        () => [
            {
                title: 'Platform admin',
                href: routes.platform.index(),
                icon: ShieldCheck,
            },
            {
                title: 'AI Usage',
                href: routes.platform.aiUsage.index(),
                icon: BarChart3,
            },
        ],
        [],
    );

    return (
        <Sidebar collapsible="icon" variant="inset">
            <SidebarHeader>
                <SidebarMenu>
                    <SidebarMenuItem>
                        <SidebarMenuButton size="lg" asChild>
                            <Link href={homeUrl}>
                                <AppLogo />
                            </Link>
                        </SidebarMenuButton>
                    </SidebarMenuItem>
                </SidebarMenu>
                <SidebarMenu>
                    <SidebarMenuItem>
                        {platformAccess ? (
                            <p className="px-2 py-3 text-sm font-medium">
                                {platformAccess.team_name}
                                <span className="block text-xs text-muted-foreground">
                                    Admin session · read only
                                </span>
                            </p>
                        ) : (
                            <TeamSwitcher />
                        )}
                    </SidebarMenuItem>
                </SidebarMenu>
            </SidebarHeader>

            <SidebarContent>
                <NavMain
                    items={mainNavItems}
                    label={investorOnly ? 'Investments' : 'Platform'}
                />
                {showBillingNav && (
                    <SidebarGroup className="px-2 py-0">
                        <SidebarMenu>
                            <SidebarMenuItem>
                                <SidebarMenuButton
                                    asChild
                                    isActive={isCurrentUrl(
                                        routes.billing.show(slug),
                                    )}
                                    tooltip="Plan & Billing"
                                >
                                    <Link
                                        href={routes.billing.show(slug)}
                                        onClick={() => setOpenMobile(false)}
                                    >
                                        <CreditCard />
                                        <span>Plan &amp; Billing</span>
                                    </Link>
                                </SidebarMenuButton>
                                {billing?.isTrialing && (
                                    <SidebarMenuBadge className="bg-amber-100 text-amber-950 dark:bg-amber-900/60 dark:text-amber-200">
                                        {billing.trialDaysRemaining}d
                                    </SidebarMenuBadge>
                                )}
                            </SidebarMenuItem>
                        </SidebarMenu>
                    </SidebarGroup>
                )}
                {canManagePlatform && (
                    <NavMain items={adminNavItems} label="Administration" />
                )}
            </SidebarContent>

            <SidebarFooter>
                <NavUser />
            </SidebarFooter>
        </Sidebar>
    );
}

export default AppSidebar;
