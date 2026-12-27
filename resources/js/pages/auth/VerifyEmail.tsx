import { Form, Head, Link, setLayoutProps, usePage } from '@inertiajs/react';
import { CheckCircle2 } from 'lucide-react';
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
        <div className="space-y-6">
            <Head title="Email verification" />

            {statusMessage === 'verification-link-sent' && (
                <div className="text-center text-sm font-medium text-green-600 dark:text-green-400">
                    A new verification link has been sent to the email address
                    you provided during registration.
                </div>
            )}

            <div className="space-y-2.5 rounded-xl border border-emerald-200 bg-emerald-50/70 p-4 text-left text-sm text-emerald-950 dark:border-emerald-900 dark:bg-emerald-950/35 dark:text-emerald-100">
                <p className="font-semibold">
                    What&apos;s unlocked as soon as you verify
                </p>
                <ul className="space-y-2 text-xs leading-relaxed text-emerald-900/90 dark:text-emerald-100/85">
                    <li className="flex items-start gap-2">
                        <CheckCircle2
                            className="mt-0.5 size-3.5 shrink-0 text-emerald-700 dark:text-emerald-300"
                            aria-hidden="true"
                        />
                        <span>
                            Guided 2-minute setup for poultry, crop, and fish
                            farms plus a 1-click Sample Farm sandbox
                        </span>
                    </li>
                    <li className="flex items-start gap-2">
                        <CheckCircle2
                            className="mt-0.5 size-3.5 shrink-0 text-emerald-700 dark:text-emerald-300"
                            aria-hidden="true"
                        />
                        <span>
                            Daily logs, stock auto-deduction, vaccine schedules,
                            and Web &amp; WhatsApp AI Assistant
                        </span>
                    </li>
                    <li className="flex items-start gap-2">
                        <CheckCircle2
                            className="mt-0.5 size-3.5 shrink-0 text-emerald-700 dark:text-emerald-300"
                            aria-hidden="true"
                        />
                        <span>
                            Full-platform free trial access — no payment card
                            required to start
                        </span>
                    </li>
                </ul>
            </div>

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
