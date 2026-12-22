import { Form, Head, setLayoutProps } from '@inertiajs/react';
import { useEffect } from 'react';
import { Heading } from '@/components/common/Heading';
import { InputError } from '@/components/common/InputError';
import { PasswordInput } from '@/components/common/PasswordInput';
import type { ManagePasskeysProps } from '@/components/settings/ManagePasskeys';
import { ManagePasskeys } from '@/components/settings/ManagePasskeys';
import type { ManageTwoFactorProps } from '@/components/settings/ManageTwoFactor';
import { ManageTwoFactor } from '@/components/settings/ManageTwoFactor';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';

type SecurityProps = {
    passwordRules: string;
} & ManagePasskeysProps &
    ManageTwoFactorProps;

export default function Security({
    passwordRules,
    canManageTwoFactor = false,
    requiresConfirmation = false,
    twoFactorEnabled = false,
    canManagePasskeys = false,
    passkeys = [],
}: SecurityProps) {
    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Security settings',
                    href: routes.security.edit(),
                },
            ],
        });
    }, []);

    return (
        <div className="space-y-12">
            <Head title="Security settings" />
            <h1 className="sr-only">Security settings</h1>

            <div className="space-y-6">
                <Heading
                    variant="small"
                    title="Update password"
                    description="Ensure your account is using a long, random password to stay secure"
                />

                <Form
                    action={routes.userPassword.update()}
                    method="put"
                    options={{ preserveScroll: true }}
                    resetOnSuccess
                    resetOnError={[
                        'password',
                        'password_confirmation',
                        'current_password',
                    ]}
                    className="space-y-6"
                >
                    {({ errors, processing }) => (
                        <>
                            <div className="grid gap-2">
                                <Label htmlFor="current_password">
                                    Current password
                                </Label>
                                <PasswordInput
                                    id="current_password"
                                    name="current_password"
                                    className="mt-1 block w-full"
                                    autoComplete="current-password"
                                    placeholder="Current password"
                                />
                                <InputError message={errors.current_password} />
                            </div>

                            <div className="grid gap-2">
                                <Label htmlFor="password">New password</Label>
                                <PasswordInput
                                    id="password"
                                    name="password"
                                    className="mt-1 block w-full"
                                    autoComplete="new-password"
                                    placeholder="New password"
                                    data-passwordrules={passwordRules}
                                />
                                <InputError message={errors.password} />
                            </div>

                            <div className="grid gap-2">
                                <Label htmlFor="password_confirmation">
                                    Confirm password
                                </Label>
                                <PasswordInput
                                    id="password_confirmation"
                                    name="password_confirmation"
                                    className="mt-1 block w-full"
                                    autoComplete="new-password"
                                    placeholder="Confirm password"
                                    data-passwordrules={passwordRules}
                                />
                                <InputError
                                    message={errors.password_confirmation}
                                />
                            </div>

                            <div className="flex items-center gap-4">
                                <Button
                                    type="submit"
                                    disabled={processing}
                                    data-test="update-password-button"
                                >
                                    {processing && <Spinner />}
                                    Save
                                </Button>
                            </div>
                        </>
                    )}
                </Form>
            </div>

            <ManageTwoFactor
                canManageTwoFactor={canManageTwoFactor}
                requiresConfirmation={requiresConfirmation}
                twoFactorEnabled={twoFactorEnabled}
            />

            <ManagePasskeys
                canManagePasskeys={canManagePasskeys}
                passkeys={passkeys}
            />
        </div>
    );
}
