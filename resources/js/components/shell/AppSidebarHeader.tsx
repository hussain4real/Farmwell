import type { ReactNode } from 'react';
import { Breadcrumbs } from '@/components/common/Breadcrumbs';
import { SidebarTrigger } from '@/components/ui/sidebar';
import type { BreadcrumbItem } from '@/types';
import { NotificationBell } from './NotificationBell';

export type AppSidebarHeaderProps = {
    breadcrumbs?: BreadcrumbItem[];
    actions?: ReactNode;
};

export function AppSidebarHeader({
    breadcrumbs = [],
    actions,
}: AppSidebarHeaderProps) {
    return (
        <header className="sticky top-0 z-30 flex min-h-14 shrink-0 items-center gap-2 border-b border-sidebar-border/70 bg-background/95 px-4 pt-[env(safe-area-inset-top)] backdrop-blur-md transition-[width,height] ease-linear group-has-data-[collapsible=icon]/sidebar-wrapper:h-12 md:static md:h-16 md:pt-0">
            <div className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
                <SidebarTrigger className="-ml-1 shrink-0" />
                {breadcrumbs.length > 0 && (
                    <Breadcrumbs breadcrumbs={breadcrumbs} />
                )}
            </div>
            {actions}
            <NotificationBell />
        </header>
    );
}

export default AppSidebarHeader;
