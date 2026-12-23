import type { ReactNode } from 'react';
import { AppContent } from '@/components/shell/AppContent';
import { AppHeader } from '@/components/shell/AppHeader';
import { AppShell } from '@/components/shell/AppShell';
import { PlatformImpersonationBanner } from '@/components/shell/PlatformImpersonationBanner';
import { PwaPullToRefresh } from '@/components/shell/PwaPullToRefresh';
import { Toaster } from '@/components/ui/sonner';
import type { BreadcrumbItem } from '@/types';

export type AppHeaderLayoutProps = {
    breadcrumbs?: BreadcrumbItem[];
    children: ReactNode;
};

export function AppHeaderLayout({
    breadcrumbs = [],
    children,
}: AppHeaderLayoutProps) {
    return (
        <AppShell variant="header">
            <AppHeader breadcrumbs={breadcrumbs} />
            <PlatformImpersonationBanner />
            <AppContent variant="header">{children}</AppContent>
            <PwaPullToRefresh />
            <Toaster />
        </AppShell>
    );
}

export default AppHeaderLayout;
