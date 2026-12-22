import type { ReactNode } from 'react';
import type { BreadcrumbItem } from '@/types';
import { AppSidebarLayout } from './app/AppSidebarLayout';

export type AppLayoutProps = {
    breadcrumbs?: BreadcrumbItem[];
    actions?: ReactNode;
    children: ReactNode;
};

export function AppLayout({
    breadcrumbs = [],
    actions,
    children,
}: AppLayoutProps) {
    return (
        <AppSidebarLayout breadcrumbs={breadcrumbs} actions={actions}>
            {children}
        </AppSidebarLayout>
    );
}

export default AppLayout;
