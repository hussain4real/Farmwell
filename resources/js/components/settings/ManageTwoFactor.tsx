import { Form } from '@inertiajs/react';
import { ShieldCheck } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Heading } from '@/components/common/Heading';
import { Button } from '@/components/ui/button';
import { Spinner } from '@/components/ui/spinner';
import { useTwoFactorAuth } from '@/hooks/useTwoFactorAuth';
import { routes } from '@/routes';
import { TwoFactorRecoveryCodes } from './TwoFactorRecoveryCodes';
import { TwoFactorSetupModal } from './TwoFactorSetupModal';

export type ManageTwoFactorProps = {
    canManageTwoFactor?: boolean;
    requiresConfirmation?: boolean;
    twoFactorEnabled?: boolean;
};

export function ManageTwoFactor({
    canManageTwoFactor = false,
    requiresConfirmation = false,
    twoFactorEnabled = false,
}: ManageTwoFactorProps) {
    const twoFactor = useTwoFactorAuth();
    const { hasSetupData, clearTwoFactorAuthData } = twoFactor;
    const [showSetupModal, setShowSetupModal] = useState(false);

    useEffect(() => {
        return () => {
            clearTwoFactorAuthData();
        };
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    if (!canManageTwoFactor) {
        return null;
    }

    return (
        <div className="space-y-6">
            <Heading
                variant="small"
                title="Two-factor authentication"
                description="Manage your two-factor authentication settings"
            />

            {!twoFactorEnabled ? (
                <div className="flex flex-col items-start justify-start space-y-4">
                    <p className="text-sm text-muted-foreground">
                        When you enable two-factor authentication, you will be
                        prompted for a secure pin during login. This pin can be
                        retrieved from a TOTP-supported application on your
                        phone.
                    </p>

                    <div>
                        {hasSetupData ? (
                            <Button
                                type="button"
                                onClick={() => setShowSetupModal(true)}
                            >
                                <ShieldCheck
                                    className="size-4"
                                    aria-hidden="true"
                                />
                                Continue setup
                            </Button>
                        ) : (
                            <Form
                                action={routes.twoFactor.enable()}
                                method="post"
                                options={{ preserveScroll: true }}
                                onSuccess={() => setShowSetupModal(true)}
                            >
                                {({ processing }) => (
                                    <Button type="submit" disabled={processing}>
                                        {processing && <Spinner />}
                                        Enable 2FA
                                    </Button>
                                )}
                            </Form>
                        )}
                    </div>
                </div>
            ) : (
                <div className="flex flex-col items-start justify-start space-y-4">
                    <p className="text-sm text-muted-foreground">
                        You will be prompted for a secure, random pin during
                        login, which you can retrieve from the TOTP-supported
                        application on your phone.
                    </p>

                    <Form
                        action={routes.twoFactor.disable()}
                        method="delete"
                        options={{ preserveScroll: true }}
                        onSuccess={() => clearTwoFactorAuthData()}
                    >
                        {({ processing }) => (
                            <Button
                                variant="destructive"
                                type="submit"
                                disabled={processing}
                            >
                                {processing && <Spinner />}
                                Disable 2FA
                            </Button>
                        )}
                    </Form>

                    <TwoFactorRecoveryCodes />
                </div>
            )}

            <TwoFactorSetupModal
                isOpen={showSetupModal}
                onOpenChange={setShowSetupModal}
                requiresConfirmation={requiresConfirmation}
                twoFactorEnabled={twoFactorEnabled}
                twoFactor={twoFactor}
            />
        </div>
    );
}

export default ManageTwoFactor;
