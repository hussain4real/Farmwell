import { Form, Head, setLayoutProps } from '@inertiajs/react';
import { CheckCircle2 } from 'lucide-react';
import { useEffect } from 'react';
import { InputError } from '@/components/common/InputError';
import { PasswordInput } from '@/components/common/PasswordInput';
import { TextLink } from '@/components/common/TextLink';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';

type RegisterProps = {
    passwordRules?: string;
    selectedPlan?: string | null;
    trialDays?: number;
};

const planDisplayNames: Record<string, string> = {
    starter: 'Starter (Free)',
    pro: 'Pro Farm',
    investor: 'Investor / Pilot',
};

export default function Register({
    passwordRules,
    selectedPlan = null,
    trialDays = 60,
}: RegisterProps) {
    const resolvedTrialDays = trialDays > 0 ? trialDays : 60;
    const planLabel = selectedPlan
        ? (planDisplayNames[selectedPlan] ?? selectedPlan)
        : null;

    useEffect(() => {
        setLayoutProps({
            title: 'Create an account',
            description: 'Enter your details below to create your account',
        });
    }, []);

    return (
        <div className="space-y-5">
            <Head title="Register" />

            <div
                role="status"
                data-test="register-trial-banner"
                className="flex items-start gap-2.5 rounded-lg border border-emerald-200 bg-emerald-50/80 px-3.5 py-3 text-sm text-emerald-950 dark:border-emerald-900 dark:bg-emerald-950/35 dark:text-emerald-100"
            >
                <CheckCircle2
                    className="mt-0.5 size-4 shrink-0 text-emerald-700 dark:text-emerald-300"
                    aria-hidden="true"
                />
                <p>
                    Includes {resolvedTrialDays}-day free full-platform trial —
                    no card required
                    {planLabel ? ` (selected: ${planLabel})` : ''}.
                </p>
            </div>

            <Form
                action={routes.registerStore()}
                method="post"
                resetOnSuccess={['password', 'password_confirmation']}
                className="flex flex-col gap-6"
            >
                {({ errors, processing }) => (
                    <>
                        {selectedPlan && (
                            <input
                                type="hidden"
                                name="plan"
                                value={selectedPlan}
                            />
                        )}

                        <div className="grid gap-6">
                            <div className="grid gap-2">
                                <Label htmlFor="name">Name</Label>
                                <Input
                                    id="name"
                                    type="text"
                                    required
                                    autoFocus
                                    tabIndex={1}
                                    autoComplete="name"
                                    name="name"
                                    placeholder="Full name"
                                />
                                <InputError message={errors.name} />
                            </div>

                            <div className="grid gap-2">
                                <Label htmlFor="email">Email address</Label>
                                <Input
                                    id="email"
                                    type="email"
                                    required
                                    tabIndex={2}
                                    autoComplete="email"
                                    spellCheck={false}
                                    name="email"
                                    placeholder="email@example.com"
                                />
                                <InputError message={errors.email} />
                            </div>

                            <div className="grid gap-2">
                                <Label htmlFor="workspace_name">
                                    Farm / Workspace name (optional)
                                </Label>
                                <Input
                                    id="workspace_name"
                                    type="text"
                                    tabIndex={3}
                                    autoComplete="organization"
                                    name="workspace_name"
                                    placeholder="e.g. Greenvale Poultry Farm"
                                />
                                <InputError message={errors.workspace_name} />
                            </div>

                            <div className="grid gap-2">
                                <Label htmlFor="password">Password</Label>
                                <PasswordInput
                                    id="password"
                                    required
                                    tabIndex={4}
                                    autoComplete="new-password"
                                    name="password"
                                    placeholder="Password"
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
                                    required
                                    tabIndex={5}
                                    autoComplete="new-password"
                                    name="password_confirmation"
                                    placeholder="Confirm password"
                                    data-passwordrules={passwordRules}
                                />
                                <InputError
                                    message={errors.password_confirmation}
                                />
                            </div>

                            <Button
                                type="submit"
                                className="mt-2 w-full"
                                tabIndex={6}
                                disabled={processing}
                                data-test="register-user-button"
                            >
                                {processing && <Spinner />}
                                Create account
                            </Button>

                            <p className="text-center text-xs leading-relaxed text-muted-foreground">
                                By creating an account, you agree to the{' '}
                                <a
                                    href={routes.terms()}
                                    className="underline underline-offset-4 hover:text-foreground"
                                >
                                    Terms of Service
                                </a>{' '}
                                and{' '}
                                <a
                                    href={routes.privacy()}
                                    className="underline underline-offset-4 hover:text-foreground"
                                >
                                    Privacy Policy
                                </a>
                                .
                            </p>
                        </div>

                        <div className="text-center text-sm text-muted-foreground">
                            Already have an account?{' '}
                            <TextLink
                                href={routes.login()}
                                className="underline underline-offset-4"
                                tabIndex={7}
                            >
                                Log in
                            </TextLink>
                        </div>
                    </>
                )}
            </Form>
        </div>
    );
}
