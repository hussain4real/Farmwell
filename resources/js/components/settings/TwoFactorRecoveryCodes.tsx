import { Form } from '@inertiajs/react';
import { Eye, EyeOff, LockKeyhole, RefreshCw } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { AlertError } from '@/components/common/AlertError';
import { Button } from '@/components/ui/button';
import {
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
} from '@/components/ui/card';
import { Spinner } from '@/components/ui/spinner';
import { useTwoFactorAuth } from '@/hooks/useTwoFactorAuth';
import { routes } from '@/routes';

export function TwoFactorRecoveryCodes() {
    const { recoveryCodesList, fetchRecoveryCodes, errors } =
        useTwoFactorAuth();
    const [isVisible, setIsVisible] = useState(false);
    const sectionRef = useRef<HTMLDivElement>(null);

    useEffect(() => {
        if (recoveryCodesList.length === 0) {
            void fetchRecoveryCodes();
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const toggleVisibility = async () => {
        if (!isVisible && recoveryCodesList.length === 0) {
            await fetchRecoveryCodes();
        }

        const next = !isVisible;
        setIsVisible(next);

        if (next) {
            setTimeout(() => {
                sectionRef.current?.scrollIntoView({ behavior: 'smooth' });
            }, 50);
        }
    };

    return (
        <Card className="w-full">
            <CardHeader>
                <CardTitle className="flex items-center gap-3">
                    <LockKeyhole className="size-4" aria-hidden="true" />
                    2FA recovery codes
                </CardTitle>
                <CardDescription>
                    Recovery codes let you regain access if you lose your 2FA
                    device. Store them in a secure password manager.
                </CardDescription>
            </CardHeader>
            <CardContent>
                <div className="flex flex-col gap-3 select-none sm:flex-row sm:items-center sm:justify-between">
                    <Button
                        type="button"
                        className="w-fit"
                        onClick={() => {
                            void toggleVisibility();
                        }}
                    >
                        {isVisible ? (
                            <EyeOff className="size-4" aria-hidden="true" />
                        ) : (
                            <Eye className="size-4" aria-hidden="true" />
                        )}
                        {isVisible ? 'Hide' : 'View'} recovery codes
                    </Button>

                    {isVisible && recoveryCodesList.length > 0 && (
                        <Form
                            action={routes.twoFactor.regenerateRecoveryCodes()}
                            method="post"
                            options={{ preserveScroll: true }}
                            onSuccess={() => {
                                void fetchRecoveryCodes();
                            }}
                        >
                            {({ processing }) => (
                                <Button
                                    variant="secondary"
                                    type="submit"
                                    disabled={processing}
                                >
                                    {processing ? (
                                        <Spinner />
                                    ) : (
                                        <RefreshCw
                                            className="size-4"
                                            aria-hidden="true"
                                        />
                                    )}
                                    Regenerate codes
                                </Button>
                            )}
                        </Form>
                    )}
                </div>

                {isVisible && (
                    <div className="mt-3 space-y-3">
                        {errors.length > 0 ? (
                            <AlertError errors={errors} />
                        ) : (
                            <>
                                <div
                                    ref={sectionRef}
                                    className="grid gap-1 rounded-lg bg-muted p-4 font-mono text-sm"
                                >
                                    {recoveryCodesList.length === 0 ? (
                                        <div className="space-y-2">
                                            {Array.from(
                                                { length: 8 },
                                                (_, idx) => (
                                                    <div
                                                        key={idx}
                                                        className="h-4 animate-pulse rounded bg-muted-foreground/20"
                                                    />
                                                ),
                                            )}
                                        </div>
                                    ) : (
                                        recoveryCodesList.map((code, index) => (
                                            <div key={index}>{code}</div>
                                        ))
                                    )}
                                </div>
                                <p className="text-xs text-muted-foreground select-none">
                                    Each recovery code can be used once to
                                    access your account and will be removed
                                    after use. If you need more, click{' '}
                                    <span className="font-bold">
                                        Regenerate codes
                                    </span>{' '}
                                    above.
                                </p>
                            </>
                        )}
                    </div>
                )}
            </CardContent>
        </Card>
    );
}

export default TwoFactorRecoveryCodes;
