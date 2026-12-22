import { Link } from '@inertiajs/react';
import { ChevronLeft, ChevronRight } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import type { Paginator } from '@/types/ui';

export type PaginationProps<T = unknown> = {
    paginator: Pick<
        Paginator<T>,
        'current_page' | 'last_page' | 'total' | 'from' | 'to' | 'links'
    >;
    preserveScroll?: boolean;
    preserveState?: boolean;
    className?: string;
};

function normalizeLabel(label: string): string {
    return label
        .replace(/&laquo;|&raquo;|«|»/g, '')
        .replace(/&hellip;/g, '…')
        .trim();
}

export function Pagination<T>({
    paginator,
    preserveScroll = true,
    preserveState = true,
    className,
}: PaginationProps<T>) {
    if (paginator.last_page <= 1 && paginator.links.length <= 3) {
        return null;
    }

    const from = paginator.from ?? null;
    const to = paginator.to ?? null;

    return (
        <nav
            aria-label="Pagination"
            className={cn(
                'flex flex-col items-center justify-between gap-3 sm:flex-row',
                className,
            )}
        >
            <p className="text-xs text-muted-foreground tabular-nums">
                {from !== null && to !== null
                    ? `Showing ${from}–${to} of ${paginator.total}`
                    : `${paginator.total} total`}
            </p>

            <div className="flex flex-wrap items-center justify-center gap-1">
                {paginator.links.map((link, index) => {
                    const isPrevious =
                        index === 0 || /previous/i.test(link.label);
                    const isNext =
                        index === paginator.links.length - 1 ||
                        /next/i.test(link.label);
                    const text = normalizeLabel(link.label);

                    const content = isPrevious ? (
                        <ChevronLeft className="size-4" aria-hidden="true" />
                    ) : isNext ? (
                        <ChevronRight className="size-4" aria-hidden="true" />
                    ) : (
                        text
                    );

                    const ariaLabel = isPrevious
                        ? 'Previous page'
                        : isNext
                          ? 'Next page'
                          : `Page ${text}`;

                    if (!link.url) {
                        return (
                            <Button
                                key={`${index}-${text}`}
                                type="button"
                                variant="outline"
                                size={isPrevious || isNext ? 'icon-sm' : 'sm'}
                                className="min-w-8 px-2.5 text-xs"
                                disabled
                                aria-label={ariaLabel}
                            >
                                {content}
                            </Button>
                        );
                    }

                    return (
                        <Button
                            key={`${index}-${text}`}
                            asChild
                            variant={link.active ? 'default' : 'outline'}
                            size={isPrevious || isNext ? 'icon-sm' : 'sm'}
                            className="min-w-8 px-2.5 text-xs tabular-nums"
                        >
                            <Link
                                href={link.url}
                                preserveScroll={preserveScroll}
                                preserveState={preserveState}
                                aria-label={ariaLabel}
                                aria-current={link.active ? 'page' : undefined}
                            >
                                {content}
                            </Link>
                        </Button>
                    );
                })}
            </div>
        </nav>
    );
}

export default Pagination;
