import { router } from '@inertiajs/react';
import type { ErrorInfo, ReactNode } from 'react';
import { Component } from 'react';

type AppErrorBoundaryProps = {
    children: ReactNode;
};

type AppErrorBoundaryState = {
    error: Error | null;
    componentStack: string | null;
};

export class AppErrorBoundary extends Component<
    AppErrorBoundaryProps,
    AppErrorBoundaryState
> {
    private removeNavigateListener: (() => void) | null = null;

    state: AppErrorBoundaryState = {
        error: null,
        componentStack: null,
    };

    static getDerivedStateFromError(
        error: Error,
    ): Partial<AppErrorBoundaryState> {
        return { error };
    }

    componentDidMount(): void {
        this.removeNavigateListener = router.on('navigate', () => {
            if (this.state.error !== null) {
                this.setState({ error: null, componentStack: null });
            }
        });
    }

    componentWillUnmount(): void {
        this.removeNavigateListener?.();
        this.removeNavigateListener = null;
    }

    componentDidCatch(error: Error, info: ErrorInfo): void {
        console.error(
            'Unhandled React render error:',
            error,
            info.componentStack,
        );
        this.setState({ componentStack: info.componentStack ?? null });
    }

    render(): ReactNode {
        const { error, componentStack } = this.state;

        if (!error) {
            return this.props.children;
        }

        const showDetails = import.meta.env.DEV;

        return (
            <div
                className="flex min-h-screen items-center justify-center bg-background p-6 text-foreground"
                role="alert"
            >
                <div className="w-full max-w-2xl space-y-4 rounded-xl border bg-card p-6 shadow-sm">
                    <h1 className="text-lg font-semibold">
                        Something went wrong
                    </h1>
                    <p className="text-sm text-muted-foreground">
                        An unexpected display error occurred on this page.
                        Reload to try again.
                    </p>
                    <button
                        type="button"
                        className="inline-flex h-9 items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground hover:bg-primary/90"
                        onClick={() => window.location.reload()}
                    >
                        Reload page
                    </button>
                    {showDetails && (
                        <pre
                            data-testid="app-error-details"
                            className="max-h-96 overflow-auto rounded-lg border bg-muted p-3 font-mono text-xs whitespace-pre-wrap"
                        >
                            {error.name}: {error.message}
                            {error.stack ? `\n\n${error.stack}` : ''}
                            {componentStack
                                ? `\n\nComponent stack:${componentStack}`
                                : ''}
                        </pre>
                    )}
                </div>
            </div>
        );
    }
}
