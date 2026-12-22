import { Head, Link, router, setLayoutProps } from '@inertiajs/react';
import { ArrowRightLeft, Eye, Pencil, Plus } from 'lucide-react';
import { useEffect } from 'react';
import { Heading } from '@/components/common/Heading';
import { CreateTeamModal } from '@/components/shell/CreateTeamModal';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    Tooltip,
    TooltipContent,
    TooltipProvider,
    TooltipTrigger,
} from '@/components/ui/tooltip';
import { routes } from '@/routes';
import type { Team } from '@/types';

type TeamsIndexProps = {
    teams: Team[];
};

export default function TeamsIndex({ teams }: TeamsIndexProps) {
    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Teams',
                    href: routes.teams.index(),
                },
            ],
        });
    }, []);

    const switchTeam = (slug: string) => {
        router.post(routes.teams.switch(slug), {}, { preserveScroll: true });
    };

    return (
        <div className="flex flex-col space-y-6">
            <Head title="Teams" />
            <h1 className="sr-only">Teams</h1>

            <div className="flex flex-wrap items-center justify-between gap-3">
                <Heading
                    variant="small"
                    title="Teams"
                    description="Manage your teams and team memberships"
                />

                <CreateTeamModal>
                    <Button data-test="teams-new-team-button">
                        <Plus className="size-4" aria-hidden="true" />
                        New team
                    </Button>
                </CreateTeamModal>
            </div>

            <div className="space-y-3">
                {teams.length > 0 ? (
                    <TooltipProvider>
                        {teams.map((team) => (
                            <div
                                key={team.id}
                                data-test="team-row"
                                className="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-4"
                            >
                                <div className="flex items-center gap-4">
                                    <div>
                                        <div className="flex flex-wrap items-center gap-2">
                                            <span className="font-medium">
                                                {team.name}
                                            </span>
                                            {team.isPersonal && (
                                                <Badge variant="secondary">
                                                    Personal
                                                </Badge>
                                            )}
                                            {team.isCurrent && (
                                                <Badge variant="outline">
                                                    Current
                                                </Badge>
                                            )}
                                        </div>
                                        {team.roleLabel && (
                                            <span className="text-sm text-muted-foreground">
                                                {team.roleLabel}
                                            </span>
                                        )}
                                    </div>
                                </div>

                                <div className="flex items-center gap-2">
                                    {!team.isCurrent && (
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() =>
                                                switchTeam(team.slug)
                                            }
                                        >
                                            <ArrowRightLeft
                                                className="size-3.5"
                                                aria-hidden="true"
                                            />
                                            Switch
                                        </Button>
                                    )}

                                    <Tooltip>
                                        <TooltipTrigger asChild>
                                            <Button
                                                data-test={
                                                    team.role === 'member'
                                                        ? 'team-view-button'
                                                        : 'team-edit-button'
                                                }
                                                variant="ghost"
                                                size="sm"
                                                asChild
                                            >
                                                <Link
                                                    href={routes.teams.edit(
                                                        team.slug,
                                                    )}
                                                    aria-label={
                                                        team.role === 'member'
                                                            ? `View ${team.name}`
                                                            : `Edit ${team.name}`
                                                    }
                                                >
                                                    {team.role === 'member' ? (
                                                        <Eye className="size-4" />
                                                    ) : (
                                                        <Pencil className="size-4" />
                                                    )}
                                                </Link>
                                            </Button>
                                        </TooltipTrigger>
                                        <TooltipContent>
                                            <p>
                                                {team.role === 'member'
                                                    ? 'View team'
                                                    : 'Edit team'}
                                            </p>
                                        </TooltipContent>
                                    </Tooltip>
                                </div>
                            </div>
                        ))}
                    </TooltipProvider>
                ) : (
                    <p className="py-8 text-center text-muted-foreground">
                        You don&apos;t belong to any teams yet.
                    </p>
                )}
            </div>
        </div>
    );
}
