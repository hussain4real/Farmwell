import { Link } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { Heading } from '@/components/common/Heading';
import { Button } from '@/components/ui/button';
import { Separator } from '@/components/ui/separator';
import { useCurrentUrl } from '@/hooks/useCurrentUrl';
import { cn, toUrl } from '@/lib/utils';
import { routes } from '@/routes';
import type { NavItem } from '@/types';

export type SettingsLayoutProps = {
    children: ReactNode;
};

const sidebarNavItems: NavItem[] = [
    {
        title: 'Profile',
        href: routes.profile.edit(),
    },
    {
        title: 'Security',
        href: routes.security.edit(),
    },
    {
        title: 'Teams',
        href: routes.teams.index(),
    },
    {
        title: 'Notifications',
        href: routes.settings.notifications.edit(),
    },
    {
        title: 'Appearance',
        href: routes.appearance.edit(),
    },
];

export function SettingsLayout({ children }: SettingsLayoutProps) {
    const { isCurrentOrParentUrl } = useCurrentUrl();

    return (
        <div className="space-y-6 px-4 py-6">
            <Heading
                title="Settings"
                description="Manage your profile and account settings"
            />

            <div className="flex flex-col lg:flex-row lg:space-x-12">
                <aside className="w-full max-w-xl lg:w-48">
                    <nav
                        className="flex flex-col space-y-1 space-x-0"
                        aria-label="Settings"
                    >
                        {sidebarNavItems.map((item) => {
                            const Icon = item.icon;

                            return (
                                <Button
                                    key={toUrl(item.href)}
                                    variant="ghost"
                                    className={cn(
                                        'w-full justify-start',
                                        isCurrentOrParentUrl(item.href) &&
                                            'bg-muted',
                                    )}
                                    asChild
                                >
                                    <Link href={item.href}>
                                        {Icon && <Icon className="h-4 w-4" />}
                                        {item.title}
                                    </Link>
                                </Button>
                            );
                        })}
                    </nav>
                </aside>

                <Separator className="my-6 lg:hidden" />

                <div className="flex-1 md:max-w-2xl">
                    <section className="max-w-xl space-y-12">
                        {children}
                    </section>
                </div>
            </div>
        </div>
    );
}

export default SettingsLayout;
