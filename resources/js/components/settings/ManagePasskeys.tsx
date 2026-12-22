import { router } from '@inertiajs/react';
import { KeyRound } from 'lucide-react';
import { Heading } from '@/components/common/Heading';
import { routes } from '@/routes';
import type { Passkey } from '@/types/auth';
import { PasskeyItem } from './PasskeyItem';
import { PasskeyRegister } from './PasskeyRegister';

export type ManagePasskeysProps = {
    canManagePasskeys?: boolean;
    passkeys?: Passkey[];
};

export function ManagePasskeys({
    canManagePasskeys = false,
    passkeys = [],
}: ManagePasskeysProps) {
    if (!canManagePasskeys) {
        return null;
    }

    const handleDelete = (id: number, onError: () => void) => {
        router.delete(routes.passkeys.destroy(id), {
            preserveScroll: true,
            onError,
        });
    };

    const handleRegisterSuccess = () => {
        router.reload();
    };

    return (
        <div className="space-y-6">
            <Heading
                variant="small"
                title="Passkeys"
                description="Manage your passkeys for passwordless sign-in"
            />

            <div className="overflow-hidden rounded-lg border border-border">
                {passkeys.length > 0 ? (
                    passkeys.map((passkey) => (
                        <PasskeyItem
                            key={passkey.id}
                            passkey={passkey}
                            onRemove={handleDelete}
                        />
                    ))
                ) : (
                    <div className="p-8 text-center">
                        <div className="mx-auto mb-4 flex size-14 items-center justify-center rounded-2xl bg-muted">
                            <KeyRound
                                className="size-7 text-muted-foreground"
                                aria-hidden="true"
                            />
                        </div>
                        <p className="font-medium">No passkeys yet</p>
                        <p className="mt-1 text-sm text-muted-foreground">
                            Add a passkey to sign in without a password
                        </p>
                    </div>
                )}
            </div>

            <PasskeyRegister onSuccess={handleRegisterSuccess} />
        </div>
    );
}

export default ManagePasskeys;
