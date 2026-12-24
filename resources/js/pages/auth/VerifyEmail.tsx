import { Form, Head, Link, setLayoutProps, usePage } from '@inertiajs/react';
import { useEffect } from 'react';
import { Button } from '@/components/ui/button';
import { Spinner } from '@/components/ui/spinner';
import { clearAssistantDrafts } from '@/lib/assistantUi';
import { routes } from '@/routes';

type VerifyEmailProps = {
    status?: string | null;
};

export default function VerifyEmail({ status }: VerifyEmailProps) {
    const page = usePage();

    useEffect(() => {
        setLayoutProps({
            title: 'Email verification',
            description:
                'Please verify your email address by clicking on the link we just emailed to you.',
        });
    }, []);

    const flashStatus =
        typeof page.flash?.status === 'string' ? page.flash.status : null;
    const statusMessage = status ?? flashStatus;

    return (
        <div>
            <Head title="Email verification" />

            {statusMessage === 'verification-link-sent' && (
                <div className="mb-4 text-center text-sm font-medium text-green-600 dark:text-green-400">
                    A new verification link has been sent to the email address
                    you provided during registration.
                </div>
            )}

            <Form
                action={routes.verification.send()}
                method="post"
                className="space-y-6 text-center"
            >
                {({ processing }) => (
                    <>
                        <Button
                            type="submit"
                            disabled={processing}
                            variant="secondary"
                        >
                            {processing && <Spinner />}
                            Resend verification email
                        </Button>

                        <Link
                            href={routes.logout()}
                            method="post"
                            as="button"
                            onClick={() => clearAssistantDrafts()}
                            className="mx-auto block text-sm text-foreground underline decoration-neutral-300 underline-offset-4 transition-colors duration-300 ease-out hover:decoration-current! dark:decoration-neutral-500"
                        >
                            Log out
                        </Link>
                    </>
                )}
            </Form>
        </div>
    );
}
