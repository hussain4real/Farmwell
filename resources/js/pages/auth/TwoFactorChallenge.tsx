import { Form, Head, setLayoutProps } from '@inertiajs/react';
import { useEffect, useMemo, useState } from 'react';
import { InputError } from '@/components/common/InputError';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import {
    InputOTP,
    InputOTPGroup,
    InputOTPSlot,
} from '@/components/ui/input-otp';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';
import type { TwoFactorConfigContent } from '@/types';

export default function TwoFactorChallenge() {
    const [showRecoveryInput, setShowRecoveryInput] = useState(false);
    const [code, setCode] = useState('');

    const authConfigContent = useMemo<TwoFactorConfigContent>(() => {
        if (showRecoveryInput) {
            return {
                title: 'Recovery code',
                description:
                    'Please confirm access to your account by entering one of your emergency recovery codes.',
                buttonText: 'login using an authentication code',
            };
        }

        return {
            title: 'Authentication code',
            description:
                'Enter the authentication code provided by your authenticator application.',
            buttonText: 'login using a recovery code',
        };
    }, [showRecoveryInput]);

    useEffect(() => {
        setLayoutProps({
            title: authConfigContent.title,
            description: authConfigContent.description,
        });
    }, [authConfigContent.description, authConfigContent.title]);

    const toggleRecoveryMode = (clearErrors: () => void) => {
        setShowRecoveryInput((prev) => !prev);
        clearErrors();
        setCode('');
    };

    return (
        <div className="space-y-6">
            <Head title="Two-factor authentication" />

            {!showRecoveryInput ? (
                <Form
                    action={routes.twoFactor.loginStore()}
                    method="post"
                    transform={() => ({ code })}
                    resetOnError
                    onError={() => setCode('')}
                    className="space-y-4"
                >
                    {({ errors, processing, clearErrors }) => (
                        <>
                            <div className="flex flex-col items-center justify-center space-y-3 text-center">
                                <div className="flex w-full items-center justify-center">
                                    <InputOTP
                                        id="otp"
                                        value={code}
                                        onChange={setCode}
                                        maxLength={6}
                                        disabled={processing}
                                        autoFocus
                                    >
                                        <InputOTPGroup>
                                            {Array.from(
                                                { length: 6 },
                                                (_, idx) => (
                                                    <InputOTPSlot
                                                        key={idx}
                                                        index={idx}
                                                    />
                                                ),
                                            )}
                                        </InputOTPGroup>
                                    </InputOTP>
                                </div>
                                <InputError message={errors.code} />
                            </div>
                            <Button
                                type="submit"
                                className="w-full"
                                disabled={processing}
                            >
                                {processing && <Spinner />}
                                Continue
                            </Button>
                            <div className="text-center text-sm text-muted-foreground">
                                <span>or you can </span>
                                <button
                                    type="button"
                                    className="text-foreground underline decoration-neutral-300 underline-offset-4 transition-colors duration-300 ease-out hover:decoration-current! dark:decoration-neutral-500"
                                    onClick={() =>
                                        toggleRecoveryMode(clearErrors)
                                    }
                                >
                                    {authConfigContent.buttonText}
                                </button>
                            </div>
                        </>
                    )}
                </Form>
            ) : (
                <Form
                    action={routes.twoFactor.loginStore()}
                    method="post"
                    resetOnError
                    className="space-y-4"
                >
                    {({ errors, processing, clearErrors }) => (
                        <>
                            <Input
                                name="recovery_code"
                                type="text"
                                placeholder="Enter recovery code"
                                autoFocus
                                required
                            />
                            <InputError message={errors.recovery_code} />
                            <Button
                                type="submit"
                                className="w-full"
                                disabled={processing}
                            >
                                {processing && <Spinner />}
                                Continue
                            </Button>
                            <div className="text-center text-sm text-muted-foreground">
                                <span>or you can </span>
                                <button
                                    type="button"
                                    className="text-foreground underline decoration-neutral-300 underline-offset-4 transition-colors duration-300 ease-out hover:decoration-current! dark:decoration-neutral-500"
                                    onClick={() =>
                                        toggleRecoveryMode(clearErrors)
                                    }
                                >
                                    {authConfigContent.buttonText}
                                </button>
                            </div>
                        </>
                    )}
                </Form>
            )}
        </div>
    );
}
