import { Link } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { AppLogoIcon } from '@/components/common/AppLogoIcon';
import {
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
} from '@/components/ui/card';
import { Toaster } from '@/components/ui/sonner';
import { routes } from '@/routes';

export type AuthCardLayoutProps = {
    title?: string;
    description?: string;
    children: ReactNode;
};

export function AuthCardLayout({
    title,
    description,
    children,
}: AuthCardLayoutProps) {
    return (
        <div className="flex min-h-svh flex-col items-center justify-center gap-6 bg-muted p-6 md:p-10">
            <div className="flex w-full max-w-md flex-col gap-6">
                <Link
                    href={routes.home()}
                    className="flex items-center gap-2 self-center font-medium"
                >
                    <div className="flex size-10 items-center justify-center rounded-xl bg-[#214d40] text-white">
                        <AppLogoIcon className="size-6" />
                    </div>
                </Link>

                <div className="flex flex-col gap-6">
                    <Card className="rounded-xl">
                        {(title || description) && (
                            <CardHeader className="px-10 pt-8 pb-0 text-center">
                                {title && (
                                    <CardTitle className="text-xl">
                                        {title}
                                    </CardTitle>
                                )}
                                {description && (
                                    <CardDescription>
                                        {description}
                                    </CardDescription>
                                )}
                            </CardHeader>
                        )}
                        <CardContent className="px-10 py-8">
                            {children}
                        </CardContent>
                    </Card>
                </div>
            </div>
            <Toaster />
        </div>
    );
}

export default AuthCardLayout;
