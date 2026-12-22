import { Form, Head, Link, setLayoutProps, usePage } from '@inertiajs/react';
import { useEffect } from 'react';
import { Heading } from '@/components/common/Heading';
import { InputError } from '@/components/common/InputError';
import { DeleteUser } from '@/components/settings/DeleteUser';
import type { WhatsappAssistantStatus } from '@/components/settings/WhatsappAssistantSettings';
import { WhatsappAssistantSettings } from '@/components/settings/WhatsappAssistantSettings';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';

type ProfileProps = {
    mustVerifyEmail?: boolean;
    status?: string | null;
    whatsappAssistant?: WhatsappAssistantStatus;
};

export default function Profile({
    mustVerifyEmail = true,
    status,
    whatsappAssistant,
}: ProfileProps) {
    const page = usePage();
    const user = page.props.auth.user;

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Profile settings',
                    href: routes.profile.edit(),
                },
            ],
        });
    }, []);

    const flashStatus =
        typeof page.flash?.status === 'string' ? page.flash.status : null;
    const statusMessage = status ?? flashStatus;

    return (
        <div className="space-y-12">
            <Head title="Profile settings" />
            <h1 className="sr-only">Profile settings</h1>

            <div className="flex flex-col space-y-6">
                <Heading
                    variant="small"
                    title="Profile"
                    description={
                        user.email
                            ? 'Update your name and email address'
                            : 'Update your name'
                    }
                />

                <Form
                    action={routes.profile.update()}
                    method="patch"
                    className="space-y-6"
                >
                    {({ errors, processing }) => (
                        <>
                            <div className="grid gap-2">
                                <Label htmlFor="name">Name</Label>
                                <Input
                                    id="name"
                                    className="mt-1 block w-full"
                                    name="name"
                                    defaultValue={user.name}
                                    required
                                    autoComplete="name"
                                    placeholder="Full name"
                                />
                                <InputError
                                    className="mt-2"
                                    message={errors.name}
                                />
                            </div>

                            {user.email && (
                                <div className="grid gap-2">
                                    <Label htmlFor="email">Email address</Label>
                                    <Input
                                        id="email"
                                        type="email"
                                        className="mt-1 block w-full"
                                        name="email"
                                        defaultValue={user.email}
                                        required
                                        autoComplete="username"
                                        placeholder="Email address"
                                    />
                                    <InputError
                                        className="mt-2"
                                        message={errors.email}
                                    />
                                </div>
                            )}

                            {user.email &&
                                mustVerifyEmail &&
                                !user.email_verified_at && (
                                    <div>
                                        <p className="-mt-4 text-sm text-muted-foreground">
                                            Your email address is unverified.{' '}
                                            <Link
                                                href={routes.verification.send()}
                                                method="post"
                                                as="button"
                                                className="text-foreground underline decoration-neutral-300 underline-offset-4 transition-colors duration-300 ease-out hover:decoration-current! dark:decoration-neutral-500"
                                            >
                                                Click here to re-send the
                                                verification email.
                                            </Link>
                                        </p>

                                        {statusMessage ===
                                            'verification-link-sent' && (
                                            <div className="mt-2 text-sm font-medium text-green-600 dark:text-green-400">
                                                A new verification link has been
                                                sent to your email address.
                                            </div>
                                        )}
                                    </div>
                                )}

                            <div className="flex items-center gap-4">
                                <Button
                                    type="submit"
                                    disabled={processing}
                                    data-test="update-profile-button"
                                >
                                    {processing && <Spinner />}
                                    Save
                                </Button>
                            </div>
                        </>
                    )}
                </Form>
            </div>

            {whatsappAssistant && (
                <WhatsappAssistantSettings status={whatsappAssistant} />
            )}

            {user.email && <DeleteUser />}
        </div>
    );
}
