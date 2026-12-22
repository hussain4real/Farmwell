import { router, usePage } from '@inertiajs/react';
import { useState } from 'react';
import { Button } from '@/components/ui/button';
import { routes } from '@/routes';

export function PlatformAccessBanner() {
    const platformAccess = usePage().props.platformAccess;
    const [exiting, setExiting] = useState(false);

    if (!platformAccess) {
        return null;
    }

    const exitAccess = () => {
        setExiting(true);
        router.delete(routes.platform.access.destroy(), {
            onFinish: () => {
                setExiting(false);
            },
        });
    };

    return (
        <aside
            aria-label="Super Admin access"
            className="flex flex-wrap items-center justify-between gap-3 border-b border-amber-300 bg-amber-50 px-4 py-3 text-amber-950 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-100"
        >
            <div className="min-w-0 text-sm">
                <p className="font-semibold">
                    Super Admin · {platformAccess.team_name} · Read only
                </p>
                <p className="mt-1 break-words">{platformAccess.reason}</p>
                <p className="mt-1 text-xs">
                    Every page visit and download is audited. Session expires{' '}
                    {new Date(
                        platformAccess.expires_at * 1000,
                    ).toLocaleTimeString()}
                    .
                </p>
            </div>
            <Button
                type="button"
                variant="outline"
                disabled={exiting}
                onClick={exitAccess}
            >
                Exit admin session
            </Button>
        </aside>
    );
}

export default PlatformAccessBanner;
