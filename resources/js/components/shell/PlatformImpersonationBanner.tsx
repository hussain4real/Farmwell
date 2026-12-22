import { router, usePage } from '@inertiajs/react';
import { UserCheck } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { routes } from '@/routes';

export function PlatformImpersonationBanner() {
    const impersonation = usePage().props.platformImpersonation;

    if (!impersonation) {
        return null;
    }

    const exitImpersonation = () => {
        router.delete(routes.platform.impersonate.destroy(), {
            preserveState: false,
        });
    };

    return (
        <div
            role="status"
            className="border-b border-sky-300 bg-sky-50 px-4 py-2.5 text-sm text-sky-950 dark:border-sky-800 dark:bg-sky-950/60 dark:text-sky-100"
        >
            <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-2">
                <div className="flex min-w-0 items-center gap-2">
                    <UserCheck className="size-4 shrink-0 text-sky-700 dark:text-sky-300" />
                    <span className="truncate">
                        <strong>
                            Impersonating {impersonation.target_user_name}
                        </strong>
                        {impersonation.target_user_email && (
                            <span className="opacity-80">
                                {' '}
                                ({impersonation.target_user_email})
                            </span>
                        )}
                        <span className="hidden opacity-80 sm:inline">
                            {' '}
                            · Started by {
                                impersonation.impersonator_name
                            } · {impersonation.reason}
                        </span>
                    </span>
                </div>
                <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="shrink-0 border-sky-400 bg-white text-sky-950 hover:bg-sky-100 dark:border-sky-700 dark:bg-sky-900 dark:text-sky-50 dark:hover:bg-sky-800"
                    onClick={exitImpersonation}
                >
                    Exit impersonation
                </Button>
            </div>
        </div>
    );
}

export default PlatformImpersonationBanner;
