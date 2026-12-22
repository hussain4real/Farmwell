import { usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { SidebarProvider } from '@/components/ui/sidebar';
import type { AppVariant } from '@/types';

export type AppShellProps = {
    variant?: AppVariant;
    children: ReactNode;
};

export function AppShell({ variant = 'sidebar', children }: AppShellProps) {
    const isOpen = usePage().props.sidebarOpen ?? true;

    if (variant === 'header') {
        return (
            <div className="flex min-h-screen w-full flex-col">{children}</div>
        );
    }

    return <SidebarProvider defaultOpen={isOpen}>{children}</SidebarProvider>;
}

export default AppShell;
