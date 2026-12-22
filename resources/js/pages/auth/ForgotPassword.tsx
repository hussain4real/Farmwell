import { Form, Head, setLayoutProps, usePage } from '@inertiajs/react';
import { useEffect } from 'react';
import { InputError } from '@/components/common/InputError';
import { TextLink } from '@/components/common/TextLink';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';

type ForgotPasswordProps = {
    status?: string | null;
};

export default function ForgotPassword({ status }: ForgotPasswordProps) {
    const page = usePage();

    useEffect(() => {
        setLayoutProps({
            title: 'Forgot password',
            description: 'Enter your email to receive a password reset link',
        });
    }, []);

    const flashStatus =
        typeof page.flash?.status === 'string' ? page.flash.status : null;
    const statusMessage = status ?? flashStatus;

    return (
        <div>
            <Head title="Forgot password" />

            {statusMessage && (
                <div className="mb-4 text-center text-sm font-medium text-green-600 dark:text-green-400">
                    {statusMessage}
                </div>
            )}

            <div className="space-y-6">
                <Form action={routes.password.email()} method="post">
                    {({ errors, processing }) => (
                        <>
                            <div className="grid gap-2">
                                <Label htmlFor="email">Email address</Label>
                                <Input
                                    id="email"
                                    type="email"
                                    name="email"
                                    autoComplete="off"
                                    autoFocus
                                    placeholder="email@example.com"
                                />
                                <InputError message={errors.email} />
                            </div>

                            <div className="my-6 flex items-center justify-start">
                                <Button
                                    type="submit"
                                    className="w-full"
                                    disabled={processing}
                                    data-test="email-password-reset-link-button"
                                >
                                    {processing && <Spinner />}
                                    Email password reset link
                                </Button>
                            </div>
                        </>
                    )}
                </Form>

                <div className="space-x-1 text-center text-sm text-muted-foreground">
                    <span>Or, return to</span>
                    <TextLink href={routes.login({ method: 'email' })}>
                        log in with email
                    </TextLink>
                </div>
            </div>
        </div>
    );
}
