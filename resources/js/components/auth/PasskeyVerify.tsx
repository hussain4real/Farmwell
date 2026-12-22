import { router } from '@inertiajs/react';
import { usePasskeyVerify } from '@laravel/passkeys/react';
import { KeyRound } from 'lucide-react';
import { useSyncExternalStore } from 'react';
import { InputError } from '@/components/common/InputError';
import { Button } from '@/components/ui/button';
import { Separator } from '@/components/ui/separator';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';

export type PasskeyVerifyProps = {
    optionsUrl?: string;
    submitUrl?: string;
    label?: string;
    loadingLabel?: string;
    separator?: string;
};

const subscribe = () => () => {};
const getClientSnapshot = () => true;
const getServerSnapshot = () => false;

export function PasskeyVerify({
    optionsUrl,
    submitUrl,
    label = 'Sign in with a passkey',
    loadingLabel = 'Authenticating...',
    separator = 'Or continue with email',
}: PasskeyVerifyProps) {
    const mounted = useSyncExternalStore(
        subscribe,
        getClientSnapshot,
        getServerSnapshot,
    );

    const { verify, isLoading, error, isSupported } = usePasskeyVerify({
        routes: {
            options: optionsUrl ?? routes.passkeys.loginOptions(),
            submit: submitUrl ?? routes.passkeys.login(),
        },
        onSuccess: (response) => {
            router.visit(response.redirect ?? '/dashboard');
        },
    });

    if (!mounted || !isSupported) {
        return null;
    }

    return (
        <div>
            <div className="grid gap-2">
                <Button
                    type="button"
                    variant="outline"
                    className="w-full"
                    disabled={isLoading}
                    onClick={() => {
                        void verify();
                    }}
                >
                    {isLoading ? (
                        <Spinner />
                    ) : (
                        <KeyRound className="size-4" aria-hidden="true" />
                    )}
                    {isLoading ? loadingLabel : label}
                </Button>

                {error && (
                    <div className="text-center">
                        <InputError message={error} />
                    </div>
                )}
            </div>

            <div className="relative my-6">
                <div className="absolute inset-0 flex items-center">
                    <Separator className="w-full" />
                </div>
                <div className="relative flex justify-center text-xs uppercase">
                    <span className="bg-background px-2 text-muted-foreground">
                        {separator}
                    </span>
                </div>
            </div>
        </div>
    );
}

export default PasskeyVerify;
