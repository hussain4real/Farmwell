import type { ReactNode } from 'react';
import { AppContent } from '@/components/shell/AppContent';
import { AppShell } from '@/components/shell/AppShell';
import { AppSidebar } from '@/components/shell/AppSidebar';
import { AppSidebarHeader } from '@/components/shell/AppSidebarHeader';
import { AssistantLauncher } from '@/components/shell/AssistantLauncher';
import { MobileQuickActionBar } from '@/components/shell/MobileQuickActionBar';
import { OfflineStatusBar } from '@/components/shell/OfflineStatusBar';
import { PlatformAccessBanner } from '@/components/shell/PlatformAccessBanner';
import { PlatformImpersonationBanner } from '@/components/shell/PlatformImpersonationBanner';
import { PwaPullToRefresh } from '@/components/shell/PwaPullToRefresh';
import { SampleFarmBanner } from '@/components/shell/SampleFarmBanner';
import { TrialBanner } from '@/components/shell/TrialBanner';
import { Toaster } from '@/components/ui/sonner';
import type { BreadcrumbItem } from '@/types';

export type AppSidebarLayoutProps = {
    breadcrumbs?: BreadcrumbItem[];
    actions?: ReactNode;
    children: ReactNode;
};

export function AppSidebarLayout({
    breadcrumbs = [],
    actions,
    children,
}: AppSidebarLayoutProps) {
    return (
        <AppShell variant="sidebar">
            <AppSidebar />
            <AppContent
                variant="sidebar"
                className="overflow-x-clip pb-[calc(5.25rem+env(safe-area-inset-bottom))] md:pb-0"
            >
                <AppSidebarHeader
                    breadcrumbs={breadcrumbs}
                    actions={actions ?? <AssistantLauncher />}
                />
                <PlatformImpersonationBanner />
                <PlatformAccessBanner />
                <TrialBanner />
                <SampleFarmBanner />
                <OfflineStatusBar />
                {children}
            </AppContent>
            <MobileQuickActionBar />
            <PwaPullToRefresh />
            <Toaster />
        </AppShell>
    );
}

export default AppSidebarLayout;
