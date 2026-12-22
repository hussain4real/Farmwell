import { Link, usePage } from '@inertiajs/react';
import type { LucideIcon } from 'lucide-react';
import {
    ClipboardCheck,
    ClipboardList,
    Handshake,
    HeartPulse,
    LayoutGrid,
    Package,
    Sprout,
    Tractor,
} from 'lucide-react';
import { useMemo } from 'react';
import { useCurrentUrl } from '@/hooks/useCurrentUrl';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';

type MobileNavItem = {
    key: string;
    label: string;
    href: string;
    icon: LucideIcon;
};

export function MobileQuickActionBar() {
    const page = usePage();
    const { isCurrentUrl } = useCurrentUrl();

    const slug = page.props.currentTeam?.slug;
    const permissions = page.props.currentTeamPermissions;

    const investorOnly =
        permissions?.canViewInvestorPortal === true &&
        permissions.canViewFarmOperations !== true &&
        permissions.canViewFinance !== true &&
        permissions.canViewInvestorAgreements !== true;

    const navItems = useMemo<MobileNavItem[]>(() => {
        if (investorOnly) {
            const items: MobileNavItem[] = [
                {
                    key: 'portfolio',
                    label: 'Portfolio',
                    href: routes.myInvestments.index(),
                    icon: LayoutGrid,
                },
            ];

            if (slug) {
                items.push(
                    {
                        key: 'portal',
                        label: 'Portal',
                        href: routes.investorPortal.index(slug),
                        icon: Handshake,
                    },
                    {
                        key: 'decisions',
                        label: 'Decisions',
                        href: routes.investorPortal.index(slug, {
                            tab: 'decisions',
                        }),
                        icon: ClipboardCheck,
                    },
                    {
                        key: 'updates',
                        label: 'Updates',
                        href: routes.investorPortal.index(slug, {
                            tab: 'updates',
                        }),
                        icon: Sprout,
                    },
                );
            }

            return items;
        }

        if (!slug) {
            return [];
        }

        return [
            {
                key: 'home',
                label: 'Home',
                href: routes.dashboard(slug),
                icon: LayoutGrid,
            },
            {
                key: 'farms',
                label: 'Farms',
                href: routes.farms.index(slug),
                icon: Tractor,
            },
            {
                key: 'diary',
                label: 'Diary',
                href: routes.fieldDiary.index(slug),
                icon: ClipboardList,
            },
            {
                key: 'stock',
                label: 'Stock',
                href: routes.inventory.index(slug),
                icon: Package,
            },
            {
                key: 'health',
                label: 'Health',
                href: routes.health.index(slug),
                icon: HeartPulse,
            },
        ];
    }, [investorOnly, slug]);

    if (navItems.length === 0) {
        return null;
    }

    const queryString = page.url.split('?')[1]?.split('#')[0] ?? '';
    const currentTab = new URLSearchParams(queryString).get('tab');

    const gridColumnsClass =
        navItems.length === 1
            ? 'grid-cols-1'
            : navItems.length === 4
              ? 'grid-cols-4'
              : 'grid-cols-5';

    const isActiveItem = (item: MobileNavItem, index: number): boolean => {
        if (investorOnly) {
            if (item.key === 'portfolio') {
                return isCurrentUrl(item.href);
            }

            if (item.key === 'decisions' || item.key === 'updates') {
                return (
                    page.url.includes('/investor-portal') &&
                    currentTab === item.key
                );
            }

            return (
                page.url.includes('/investor-portal') &&
                currentTab !== 'decisions' &&
                currentTab !== 'updates'
            );
        }

        if (index === 0) {
            return isCurrentUrl(item.href);
        }

        return page.url === item.href || page.url.startsWith(`${item.href}/`);
    };

    return (
        <nav
            aria-label="Mobile quick navigation"
            className={cn(
                'fixed inset-x-0 bottom-0 z-40 grid border-t bg-card/95 pb-[env(safe-area-inset-bottom)] backdrop-blur-md md:hidden',
                gridColumnsClass,
            )}
        >
            {navItems.map((item, index) => {
                const Icon = item.icon;
                const active = isActiveItem(item, index);

                return (
                    <Link
                        key={item.key}
                        href={item.href}
                        aria-current={active ? 'page' : undefined}
                        className={cn(
                            'relative flex min-h-14 flex-col items-center justify-center gap-1 py-2 text-[11px] font-medium transition-colors',
                            active
                                ? 'text-primary'
                                : 'text-muted-foreground hover:text-foreground',
                        )}
                    >
                        {active && (
                            <span className="absolute inset-x-3 top-0 h-0.5 rounded-b-full bg-primary" />
                        )}
                        <Icon className="size-5" />
                        <span>{item.label}</span>
                    </Link>
                );
            })}
        </nav>
    );
}

export default MobileQuickActionBar;
