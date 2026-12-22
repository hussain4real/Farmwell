import { Form, Head, setLayoutProps } from '@inertiajs/react';
import { useEffect } from 'react';
import { InputError } from '@/components/common/InputError';
import { PasswordInput } from '@/components/common/PasswordInput';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';

export default function ConfirmPassword() {
    useEffect(() => {
        setLayoutProps({
            title: 'Confirm password',
            description:
                'This is a secure area of the application. Please confirm your password before continuing.',
        });
    }, []);

    return (
        <div>
            <Head title="Confirm password" />

            <Form
                action={routes.password.confirmStore()}
                method="post"
                resetOnSuccess
            >
                {({ errors, processing }) => (
                    <div className="space-y-6">
                        <div className="grid gap-2">
                            <Label htmlFor="password">Password</Label>
                            <PasswordInput
                                id="password"
                                name="password"
                                className="mt-1 block w-full"
                                required
                                autoComplete="current-password"
                                autoFocus
                            />
                            <InputError message={errors.password} />
                        </div>

                        <div className="flex items-center">
                            <Button
                                type="submit"
                                className="w-full"
                                disabled={processing}
                                data-test="confirm-password-button"
                            >
                                {processing && <Spinner />}
                                Confirm password
                            </Button>
                        </div>
                    </div>
                )}
            </Form>
        </div>
    );
}
