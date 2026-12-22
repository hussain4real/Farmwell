import type { ReactNode } from 'react';
import { cn } from '@/lib/utils';

export type PageHeroProps = {
    eyebrow?: string;
    title: string;
    description?: string;
    badges?: ReactNode;
    actions?: ReactNode;
    metrics?: ReactNode;
    className?: string;
};

export function PageHero({
    eyebrow,
    title,
    description,
    badges,
    actions,
    metrics,
    className,
}: PageHeroProps) {
    return (
        <section
            className={cn(
                'overflow-hidden rounded-2xl border border-[#245c4b]/30 bg-gradient-to-br from-[#1b4d3e] via-[#1f5948] to-[#163f33] text-white shadow-sm dark:border-emerald-900/50 dark:from-[#13352b] dark:via-[#163e32] dark:to-[#0e2a21]',
                className,
            )}
        >
            <div className="flex flex-col justify-between gap-4 px-4 py-5 sm:px-7 sm:py-7 lg:flex-row lg:items-end">
                <div className="max-w-2xl space-y-2">
                    {eyebrow && (
                        <p className="text-xs font-semibold tracking-wider text-emerald-200/90 uppercase">
                            {eyebrow}
                        </p>
                    )}
                    <div className="flex flex-wrap items-center gap-3">
                        <h1 className="text-2xl font-semibold tracking-tight sm:text-3xl">
                            {title}
                        </h1>
                        {badges}
                    </div>
                    {description && (
                        <p className="max-w-xl text-sm leading-relaxed text-emerald-100/85">
                            {description}
                        </p>
                    )}
                </div>
                {actions && (
                    <div className="flex flex-wrap items-center gap-2 [&>*]:flex-1 sm:[&>*]:flex-initial">
                        {actions}
                    </div>
                )}
            </div>
            {metrics && (
                <div className="grid grid-cols-2 border-t border-white/15 bg-black/10 sm:grid-cols-4">
                    {metrics}
                </div>
            )}
        </section>
    );
}

export default PageHero;
