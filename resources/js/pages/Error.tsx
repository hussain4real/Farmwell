import { Head, Link } from '@inertiajs/react';
import { ArrowLeft, Sprout } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { routes } from '@/routes';

type ErrorPageProps = {
    error: {
        status: number;
        message: string;
    };
};

const statusHints: Record<number, { title: string; fallback: string }> = {
    403: {
        title: 'Access denied',
        fallback: 'You do not have permission to view this page.',
    },
    404: {
        title: 'Page not found',
        fallback: 'The page you are looking for could not be found.',
    },
    410: {
        title: 'Link expired',
        fallback: 'This invitation or resource is no longer available.',
    },
    419: {
        title: 'Session expired',
        fallback: 'Your session expired. Refresh the page and try again.',
    },
    429: {
        title: 'Too many requests',
        fallback: 'Please wait a moment before trying again.',
    },
    500: {
        title: 'Server error',
        fallback: 'Something went wrong on our end. Please try again shortly.',
    },
    503: {
        title: 'Temporarily unavailable',
        fallback: 'Farmwell is currently undergoing maintenance.',
    },
};

export default function ErrorPage({ error }: ErrorPageProps) {
    const hint = statusHints[error.status];
    const title = hint?.title ?? `Error ${error.status}`;
    const message =
        error.message || hint?.fallback || 'An unexpected error occurred.';

    return (
        <div className="flex min-h-svh flex-col items-center justify-center bg-background px-6 py-12 text-foreground">
            <Head title={`${error.status} ${title}`} />
            <main className="flex w-full max-w-md flex-col items-center gap-5 rounded-2xl border bg-card p-8 text-center shadow-xs">
                <span className="flex size-11 items-center justify-center rounded-xl bg-[#1b4d3e] text-white">
                    <Sprout className="size-6" aria-hidden="true" />
                </span>
                <div className="space-y-2">
                    <p className="text-xs font-semibold tracking-widest text-muted-foreground uppercase tabular-nums">
                        Error {error.status}
                    </p>
                    <h1 className="text-2xl font-semibold tracking-tight">
                        {title}
                    </h1>
                    <p className="text-sm leading-relaxed text-muted-foreground">
                        {message}
                    </p>
                </div>
                <div className="flex flex-wrap items-center justify-center gap-2 pt-2">
                    <Button asChild>
                        <Link href={routes.home()}>
                            <ArrowLeft className="size-4" aria-hidden="true" />
                            Back to Farmwell
                        </Link>
                    </Button>
                </div>
            </main>
        </div>
    );
}
