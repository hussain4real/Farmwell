import { usePasskeyRegister } from '@laravel/passkeys/react';
import type { FormEvent } from 'react';
import { useState, useSyncExternalStore } from 'react';
import { InputError } from '@/components/common/InputError';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { routes } from '@/routes';

export type PasskeyRegisterProps = {
    onSuccess: () => void;
};

const subscribe = () => () => {};
const getClientSnapshot = () => true;
const getServerSnapshot = () => false;

function getDefaultPasskeyName(): string {
    if (typeof navigator === 'undefined') {
        return '';
    }

    const ua = navigator.userAgent;
    const browser = ['Chrome', 'Firefox', 'Safari', 'Edge', 'Opera'].find(
        (candidate) => new RegExp(candidate).test(ua),
    );
    const os = ['iPhone', 'iPad', 'Android', 'Mac', 'Windows'].find(
        (candidate) => new RegExp(candidate).test(ua),
    );

    return [browser, os].filter(Boolean).join(' on ') || '';
}

export function PasskeyRegister({ onSuccess }: PasskeyRegisterProps) {
    const mounted = useSyncExternalStore(
        subscribe,
        getClientSnapshot,
        getServerSnapshot,
    );
    const [name, setName] = useState(() => getDefaultPasskeyName());
    const [showForm, setShowForm] = useState(false);

    const { register, isLoading, error, isSupported } = usePasskeyRegister({
        routes: {
            options: routes.passkeys.registerOptions(),
            submit: routes.passkeys.store(),
        },
        onSuccess: () => {
            setName('');
            setShowForm(false);
            onSuccess();
        },
    });

    if (!mounted) {
        return null;
    }

    if (!isSupported) {
        return (
            <div className="text-sm text-muted-foreground">
                Passkeys are not supported in this browser.
            </div>
        );
    }

    if (!showForm) {
        return (
            <Button
                type="button"
                variant="outline"
                onClick={() => {
                    if (!name) {
                        setName(getDefaultPasskeyName());
                    }

                    setShowForm(true);
                }}
            >
                Add passkey
            </Button>
        );
    }

    const handleSubmit = (event: FormEvent) => {
        event.preventDefault();

        if (!name.trim()) {
            return;
        }

        void register(name.trim());
    };

    const handleCancel = () => {
        setShowForm(false);
        setName('');
    };

    return (
        <form
            onSubmit={handleSubmit}
            className="space-y-4 rounded-lg border border-border bg-muted/50 p-4"
        >
            <div className="grid gap-2">
                <Label htmlFor="passkey-name">Passkey name</Label>
                <Input
                    id="passkey-name"
                    type="text"
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                    placeholder="e.g., MacBook Pro, iPhone"
                    className="mt-1 block w-full border-foreground/20"
                    autoFocus
                />
                <p className="text-xs text-muted-foreground">
                    A name helps you identify this passkey later.
                </p>
            </div>

            {error && <InputError message={error} />}

            <div className="flex gap-2">
                <Button type="submit" disabled={isLoading || !name.trim()}>
                    {isLoading ? 'Registering...' : 'Register passkey'}
                </Button>
                <Button type="button" variant="ghost" onClick={handleCancel}>
                    Cancel
                </Button>
            </div>
        </form>
    );
}

export default PasskeyRegister;
