import { Form, Head, setLayoutProps, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';
import { PasskeyVerify } from '@/components/auth/PasskeyVerify';
import { InputError } from '@/components/common/InputError';
import { PasswordInput } from '@/components/common/PasswordInput';
import { TextLink } from '@/components/common/TextLink';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';

type LoginProps = {
    status?: string | null;
    canResetPassword?: boolean;
    phoneLoginEnabled?: boolean;
};

export default function Login({
    status,
    canResetPassword = true,
    phoneLoginEnabled = false,
}: LoginProps) {
    const page = usePage();
    const [remember, setRemember] = useState(false);

    useEffect(() => {
        setLayoutProps({
            title: 'Log in to your account',
            description: 'Enter your email and password below to log in',
        });
    }, []);

    const flashStatus =
        typeof page.flash?.status === 'string' ? page.flash.status : null;
    const statusMessage = status ?? flashStatus;

    return (
        <div>
            <Head title="Log in" />

            {statusMessage && (
                <div className="mb-4 text-center text-sm font-medium text-green-600 dark:text-green-400">
                    {statusMessage}
                </div>
            )}

            {phoneLoginEnabled && (
                <Button asChild variant="outline" className="mb-4 w-full">
                    <TextLink
                        href={routes.phoneLogin.show()}
                        className="no-underline"
                    >
                        Sign in with phone
                    </TextLink>
                </Button>
            )}

            <PasskeyVerify />

            <Form
                action={routes.loginStore()}
                method="post"
                resetOnSuccess={['password']}
                transform={(data) => ({ ...data, remember })}
                className="flex flex-col gap-6"
            >
                {({ errors, processing }) => (
                    <>
                        <div className="grid gap-6">
                            <div className="grid gap-2">
                                <Label htmlFor="email">Email address</Label>
                                <Input
                                    id="email"
                                    type="email"
                                    name="email"
                                    required
                                    autoFocus
                                    tabIndex={1}
                                    autoComplete="email"
                                    placeholder="email@example.com"
                                />
                                <InputError message={errors.email} />
                            </div>

                            <div className="grid gap-2">
                                <div className="flex items-center justify-between">
                                    <Label htmlFor="password">Password</Label>
                                    {canResetPassword && (
                                        <TextLink
                                            href={routes.password.request()}
                                            className="text-sm"
                                            tabIndex={5}
                                        >
                                            Forgot your password?
                                        </TextLink>
                                    )}
                                </div>
                                <PasswordInput
                                    id="password"
                                    name="password"
                                    required
                                    tabIndex={2}
                                    autoComplete="current-password"
                                    placeholder="Password"
                                />
                                <InputError message={errors.password} />
                            </div>

                            <div className="flex items-center justify-between">
                                <Label
                                    htmlFor="remember"
                                    className="flex items-center gap-3"
                                >
                                    <Checkbox
                                        id="remember"
                                        checked={remember}
                                        onCheckedChange={(checked) =>
                                            setRemember(checked === true)
                                        }
                                        tabIndex={3}
                                    />
                                    <span>Remember me</span>
                                </Label>
                            </div>

                            <Button
                                type="submit"
                                className="mt-4 w-full"
                                tabIndex={4}
                                disabled={processing}
                                data-test="login-button"
                            >
                                {processing && <Spinner />}
                                Log in
                            </Button>
                        </div>

                        <div className="text-center text-sm text-muted-foreground">
                            Don&apos;t have an account?{' '}
                            <TextLink href={routes.register()} tabIndex={5}>
                                Sign up
                            </TextLink>
                        </div>
                    </>
                )}
            </Form>
        </div>
    );
}
