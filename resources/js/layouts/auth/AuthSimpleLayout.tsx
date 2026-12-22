import { Link } from '@inertiajs/react';
import { Sprout } from 'lucide-react';
import type { ReactNode } from 'react';
import { Toaster } from '@/components/ui/sonner';
import { routes } from '@/routes';

export type AuthSimpleLayoutProps = {
    title?: string;
    description?: string;
    children: ReactNode;
};

export function AuthSimpleLayout({
    title,
    description,
    children,
}: AuthSimpleLayoutProps) {
    return (
        <div className="flex min-h-svh flex-col items-center justify-center gap-6 bg-background p-6 md:p-10">
            <div className="w-full max-w-sm">
                <div className="flex flex-col gap-8">
                    <div className="flex flex-col items-center gap-4">
                        <Link
                            href={routes.home()}
                            className="flex flex-col items-center gap-2 font-medium"
                        >
                            <div className="mb-1 flex size-11 items-center justify-center rounded-xl bg-[#214d40] text-white">
                                <Sprout className="size-6" />
                            </div>
                            <span className="text-base font-semibold">
                                Farmwell
                            </span>
                        </Link>
                        {(title || description) && (
                            <div className="space-y-2 text-center">
                                {title && (
                                    <h1 className="text-xl font-medium">
                                        {title}
                                    </h1>
                                )}
                                {description && (
                                    <p className="text-center text-sm text-muted-foreground">
                                        {description}
                                    </p>
                                )}
                            </div>
                        )}
                    </div>
                    {children}
                </div>
            </div>
            <Toaster />
        </div>
    );
}

export default AuthSimpleLayout;
