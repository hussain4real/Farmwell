import { Link, router, usePage } from '@inertiajs/react';
import { FlaskConical, PlusCircle, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { ConfirmDialog } from '@/components/common/ConfirmDialog';
import { Button } from '@/components/ui/button';
import { routes } from '@/routes';

export function SampleFarmBanner() {
    const page = usePage();
    const currentTeam = page.props.currentTeam;
    const hasSampleFarm =
        page.props.currentTeamFeatures?.hasSampleFarm === true;
    const canManageFarmOperations =
        page.props.currentTeamPermissions?.canManageFarmOperations === true;
    const [confirmOpen, setConfirmOpen] = useState(false);
    const [clearing, setClearing] = useState(false);

    if (!currentTeam || page.props.platformAccess || !hasSampleFarm) {
        return null;
    }

    const handleClearSampleData = () => {
        setClearing(true);
        router.delete(routes.sampleFarm.destroy(currentTeam.slug), {
            preserveScroll: true,
            onFinish: () => {
                setClearing(false);
                setConfirmOpen(false);
            },
        });
    };

    return (
        <div
            role="status"
            data-test="sample-farm-banner"
            className="border-b border-emerald-200 bg-emerald-50/80 px-4 py-2.5 text-xs text-emerald-950 sm:px-6 dark:border-emerald-900 dark:bg-emerald-950/35 dark:text-emerald-100"
        >
            <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                    <FlaskConical
                        className="size-4 shrink-0 text-emerald-700 dark:text-emerald-300"
                        aria-hidden="true"
                    />
                    <span className="font-medium">
                        You are exploring a live Sample Farm sandbox — sample
                        data does not count toward your plan farm limit.
                    </span>
                </div>

                {canManageFarmOperations && (
                    <div className="flex flex-wrap items-center gap-2">
                        <Button
                            asChild
                            size="sm"
                            variant="default"
                            className="h-7 px-2.5 text-xs"
                        >
                            <Link
                                href={routes.onboarding.index(currentTeam.slug)}
                            >
                                <PlusCircle
                                    className="mr-1 size-3.5"
                                    aria-hidden="true"
                                />
                                Onboard my real farm
                            </Link>
                        </Button>
                        <Button
                            type="button"
                            size="sm"
                            variant="outline"
                            className="h-7 border-emerald-300 bg-white/80 px-2.5 text-xs text-emerald-950 hover:bg-white dark:border-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-100 dark:hover:bg-emerald-900/60"
                            disabled={clearing}
                            onClick={() => setConfirmOpen(true)}
                        >
                            <Trash2
                                className="mr-1 size-3.5"
                                aria-hidden="true"
                            />
                            Clear sample data
                        </Button>
                    </div>
                )}
            </div>

            {canManageFarmOperations && (
                <ConfirmDialog
                    open={confirmOpen}
                    onOpenChange={setConfirmOpen}
                    title="Clear sample farm data?"
                    description="This permanently removes the seeded sample farm, cycles, logs, and demo records from this workspace. Your real farms and settings will not be affected."
                    confirmLabel="Clear sample data"
                    cancelLabel="Keep exploring"
                    variant="destructive"
                    processing={clearing}
                    onConfirm={handleClearSampleData}
                />
            )}
        </div>
    );
}

export default SampleFarmBanner;
