import type { ReactNode } from 'react';
import { AuthSimpleLayout } from './auth/AuthSimpleLayout';

export type AuthLayoutProps = {
    title?: string;
    description?: string;
    children: ReactNode;
};

export function AuthLayout({
    title = '',
    description = '',
    children,
}: AuthLayoutProps) {
    return (
        <AuthSimpleLayout title={title} description={description}>
            {children}
        </AuthSimpleLayout>
    );
}

export default AuthLayout;
