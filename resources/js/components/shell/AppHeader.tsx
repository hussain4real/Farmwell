import { Link, usePage } from '@inertiajs/react';
import {
    ClipboardList,
    Handshake,
    HeartPulse,
    Landmark,
    LayoutGrid,
    Menu,
    MessageSquare,
    Package,
    Tractor,
} from 'lucide-react';
import { useMemo } from 'react';
import { AppLogo } from '@/components/common/AppLogo';
import { AppLogoIcon } from '@/components/common/AppLogoIcon';
import { Breadcrumbs } from '@/components/common/Breadcrumbs';
import { UserMenuContent } from '@/components/common/UserMenuContent';
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import {
    NavigationMenu,
    NavigationMenuItem,
    NavigationMenuList,
    navigationMenuTriggerStyle,
} from '@/components/ui/navigation-menu';
import {
    Sheet,
    SheetContent,
    SheetHeader,
    SheetTitle,
    SheetTrigger,
} from '@/components/ui/sheet';
import { useCurrentUrl } from '@/hooks/useCurrentUrl';
import { getInitials } from '@/hooks/useInitials';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type { BreadcrumbItem, NavItem } from '@/types';
import { TeamSwitcher } from './TeamSwitcher';

export type AppHeaderProps = {
    breadcrumbs?: BreadcrumbItem[];
};

const activeItemStyles =
    'text-neutral-900 dark:bg-neutral-800 dark:text-neutral-100';

export function AppHeader({ breadcrumbs = [] }: AppHeaderProps) {
    const page = usePage();
    const { isCurrentUrl, whenCurrentUrl } = useCurrentUrl();
    const user = page.props.auth?.user;
    const slug = page.props.currentTeam?.slug ?? '';
    const permissions = page.props.currentTeamPermissions;

    const homeUrl = slug ? routes.dashboard(slug) : routes.home();

    const mainNavItems = useMemo<NavItem[]>(() => {
        if (!slug) {
            return [];
        }

        const items: NavItem[] = [
            {
                title: 'Dashboard',
                href: routes.dashboard(slug),
                icon: LayoutGrid,
            },
        ];

        if (permissions?.canViewFarmOperations) {
            items.push(
                {
                    title: 'Farms',
                    href: routes.farms.index(slug),
                    icon: Tractor,
                },
                {
                    title: 'Field Diary',
                    href: routes.fieldDiary.index(slug),
                    icon: ClipboardList,
                },
                {
                    title: 'Inventory',
                    href: routes.inventory.index(slug),
                    icon: Package,
                },
                {
                    title: 'Health & Vet',
                    href: routes.health.index(slug),
                    icon: HeartPulse,
                },
                {
                    title: 'WhatsApp Intake',
                    href: routes.whatsappIntakes.index(slug),
                    icon: MessageSquare,
                },
            );
        }

        if (permissions?.canViewFinance) {
            items.push({
                title: 'Finance',
                href: routes.finance.index(slug),
                icon: Landmark,
            });
        }

        if (permissions?.canViewInvestorAgreements) {
            items.push({
                title: 'Investors',
                href: routes.investors.index(slug),
                icon: Handshake,
            });
        }

        if (permissions?.canViewApprovalRequests) {
            items.push({
                title: 'Approvals',
                href: routes.investors.approvals.index(slug),
                icon: Handshake,
            });
        }

        return items;
    }, [permissions, slug]);

    return (
        <div>
            <div className="border-b border-sidebar-border/80">
                <div className="mx-auto flex h-16 items-center px-4 md:max-w-7xl">
                    <div className="lg:hidden">
                        <Sheet>
                            <SheetTrigger asChild>
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon"
                                    className="mr-2 h-9 w-9"
                                    aria-label="Open navigation menu"
                                >
                                    <Menu className="h-5 w-5" />
                                </Button>
                            </SheetTrigger>
                            <SheetContent side="left" className="w-[300px] p-6">
                                <SheetTitle className="sr-only">
                                    Navigation menu
                                </SheetTitle>
                                <SheetHeader className="flex justify-start p-0 text-left">
                                    <div className="flex aspect-square size-8 items-center justify-center rounded-lg bg-[#214d40] text-white">
                                        <AppLogoIcon className="size-5" />
                                    </div>
                                </SheetHeader>
                                <div className="flex h-full flex-1 flex-col justify-between space-y-4 py-6">
                                    <nav className="-mx-3 space-y-1">
                                        {mainNavItems.map((item) => {
                                            const Icon = item.icon;

                                            return (
                                                <Link
                                                    key={item.title}
                                                    href={item.href}
                                                    className={cn(
                                                        'flex items-center gap-x-3 rounded-lg px-3 py-2 text-sm font-medium hover:bg-accent',
                                                        whenCurrentUrl(
                                                            item.href,
                                                            activeItemStyles,
                                                            '',
                                                        ),
                                                    )}
                                                >
                                                    {Icon && (
                                                        <Icon className="h-5 w-5" />
                                                    )}
                                                    {item.title}
                                                </Link>
                                            );
                                        })}
                                    </nav>
                                </div>
                            </SheetContent>
                        </Sheet>
                    </div>

                    <Link href={homeUrl} className="flex items-center gap-x-2">
                        <AppLogo />
                    </Link>

                    <div className="hidden h-full lg:flex lg:flex-1">
                        <NavigationMenu className="ml-10 flex h-full items-stretch">
                            <NavigationMenuList className="flex h-full items-stretch space-x-2">
                                {mainNavItems.map((item) => {
                                    const Icon = item.icon;

                                    return (
                                        <NavigationMenuItem
                                            key={item.title}
                                            className="relative flex h-full items-center"
                                        >
                                            <Link
                                                className={cn(
                                                    navigationMenuTriggerStyle(),
                                                    whenCurrentUrl(
                                                        item.href,
                                                        activeItemStyles,
                                                        '',
                                                    ),
                                                    'h-9 cursor-pointer px-3',
                                                )}
                                                href={item.href}
                                            >
                                                {Icon && (
                                                    <Icon className="mr-2 h-4 w-4" />
                                                )}
                                                {item.title}
                                            </Link>
                                            {isCurrentUrl(item.href) && (
                                                <div className="absolute bottom-0 left-0 h-0.5 w-full translate-y-px bg-black dark:bg-white" />
                                            )}
                                        </NavigationMenuItem>
                                    );
                                })}
                            </NavigationMenuList>
                        </NavigationMenu>
                    </div>

                    <div className="ml-auto flex items-center space-x-2">
                        {user && (
                            <DropdownMenu>
                                <DropdownMenuTrigger asChild>
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="icon"
                                        className="relative size-10 w-auto rounded-full p-1 focus-within:ring-2 focus-within:ring-primary"
                                    >
                                        <Avatar className="size-8 overflow-hidden rounded-full">
                                            {user.avatar && (
                                                <AvatarImage
                                                    src={user.avatar}
                                                    alt={user.name}
                                                />
                                            )}
                                            <AvatarFallback className="rounded-lg bg-neutral-200 font-semibold text-black dark:bg-neutral-700 dark:text-white">
                                                {getInitials(user.name)}
                                            </AvatarFallback>
                                        </Avatar>
                                    </Button>
                                </DropdownMenuTrigger>
                                <DropdownMenuContent
                                    align="end"
                                    className="w-56"
                                >
                                    <UserMenuContent user={user} />
                                </DropdownMenuContent>
                            </DropdownMenu>
                        )}

                        <TeamSwitcher inHeader />
                    </div>
                </div>
            </div>

            {breadcrumbs.length > 1 && (
                <div className="flex w-full border-b border-sidebar-border/70">
                    <div className="mx-auto flex h-12 w-full items-center justify-start px-4 text-neutral-500 md:max-w-7xl">
                        <Breadcrumbs breadcrumbs={breadcrumbs} />
                    </div>
                </div>
            )}
        </div>
    );
}

export default AppHeader;
