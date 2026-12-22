import { Head, Link } from '@inertiajs/react';
import { Sprout } from 'lucide-react';

interface Props {
    error: {
        status: number;
        message: string;
    };
}

export default function ErrorPage({ error }: Props) {
    return (
        <>
            <Head title={`${error.status}`} />
            <div className="flex min-h-screen flex-col items-center justify-center bg-background px-6 text-foreground">
                <main className="flex flex-col items-center gap-4 text-center">
                    <span className="flex size-10 items-center justify-center rounded-xl bg-primary text-primary-foreground">
                        <Sprout className="size-5" />
                    </span>
                    <div className="flex items-center gap-4 text-muted-foreground">
                        <span className="border-r border-border pr-4 text-lg font-semibold text-foreground">
                            {error.status}
                        </span>
                        <p className="text-sm">{error.message}</p>
                    </div>
                    <Link
                        href="/"
                        className="mt-2 rounded-lg bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90"
                    >
                        Back to Farmwell
                    </Link>
                </main>
            </div>
        </>
    );
}
