import { Form } from '@inertiajs/react';
import { Check, Copy, ScanLine } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { AlertError } from '@/components/common/AlertError';
import { InputError } from '@/components/common/InputError';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import {
    InputOTP,
    InputOTPGroup,
    InputOTPSlot,
} from '@/components/ui/input-otp';
import { Spinner } from '@/components/ui/spinner';
import { useAppearance } from '@/hooks/useAppearance';
import type { UseTwoFactorAuthReturn } from '@/hooks/useTwoFactorAuth';
import { routes } from '@/routes';

export type TwoFactorSetupModalProps = {
    isOpen: boolean;
    onOpenChange: (open: boolean) => void;
    requiresConfirmation: boolean;
    twoFactorEnabled: boolean;
    twoFactor: Pick<
        UseTwoFactorAuthReturn,
        | 'qrCodeSvg'
        | 'manualSetupKey'
        | 'errors'
        | 'fetchSetupData'
        | 'clearErrors'
    >;
};

export function TwoFactorSetupModal({
    isOpen,
    onOpenChange,
    requiresConfirmation,
    twoFactorEnabled,
    twoFactor,
}: TwoFactorSetupModalProps) {
    const { resolvedAppearance } = useAppearance();
    const [showVerificationStep, setShowVerificationStep] = useState(false);
    const [code, setCode] = useState('');
    const [copied, setCopied] = useState(false);
    const hasFetchedForOpenRef = useRef(false);

    const { qrCodeSvg, manualSetupKey, errors, fetchSetupData } = twoFactor;

    useEffect(() => {
        if (!isOpen) {
            hasFetchedForOpenRef.current = false;

            return;
        }

        if ((!qrCodeSvg || !manualSetupKey) && !hasFetchedForOpenRef.current) {
            hasFetchedForOpenRef.current = true;
            void fetchSetupData();
        }
    }, [isOpen, qrCodeSvg, manualSetupKey, fetchSetupData]);

    const handleOpenChange = (nextOpen: boolean) => {
        if (!nextOpen) {
            setShowVerificationStep(false);
            setCode('');
        }

        onOpenChange(nextOpen);
    };

    const handleModalNextStep = () => {
        if (requiresConfirmation) {
            setShowVerificationStep(true);

            return;
        }

        handleOpenChange(false);
    };

    const copyKey = async () => {
        if (!manualSetupKey || !navigator.clipboard) {
            return;
        }

        await navigator.clipboard.writeText(manualSetupKey);
        setCopied(true);
        setTimeout(() => {
            setCopied(false);
        }, 1800);
    };

    const modalConfig = twoFactorEnabled
        ? {
              title: 'Two-factor authentication enabled',
              description:
                  'Two-factor authentication is now enabled. Scan the QR code or enter the setup key in your authenticator app.',
              buttonText: 'Close',
          }
        : showVerificationStep
          ? {
                title: 'Verify authentication code',
                description:
                    'Enter the 6-digit code from your authenticator app',
                buttonText: 'Continue',
            }
          : {
                title: 'Enable two-factor authentication',
                description:
                    'To finish enabling two-factor authentication, scan the QR code or enter the setup key in your authenticator app',
                buttonText: 'Continue',
            };

    return (
        <Dialog open={isOpen} onOpenChange={handleOpenChange}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader className="flex flex-col items-center justify-center">
                    <div className="mb-3 w-auto rounded-full border border-border bg-card p-0.5 shadow-sm">
                        <div className="relative overflow-hidden rounded-full border border-border bg-muted p-2.5">
                            <div className="absolute inset-0 grid grid-cols-5 opacity-50">
                                {Array.from({ length: 5 }, (_, idx) => (
                                    <div
                                        key={`col-${idx}`}
                                        className="border-r border-border last:border-r-0"
                                    />
                                ))}
                            </div>
                            <div className="absolute inset-0 grid grid-rows-5 opacity-50">
                                {Array.from({ length: 5 }, (_, idx) => (
                                    <div
                                        key={`row-${idx}`}
                                        className="border-b border-border last:border-b-0"
                                    />
                                ))}
                            </div>
                            <ScanLine
                                className="relative z-20 size-6 text-foreground"
                                aria-hidden="true"
                            />
                        </div>
                    </div>
                    <DialogTitle>{modalConfig.title}</DialogTitle>
                    <DialogDescription className="text-center">
                        {modalConfig.description}
                    </DialogDescription>
                </DialogHeader>

                <div className="relative flex w-auto flex-col items-center justify-center space-y-5">
                    {!showVerificationStep ? (
                        errors.length > 0 ? (
                            <AlertError errors={errors} />
                        ) : (
                            <>
                                <div className="relative mx-auto flex max-w-md items-center overflow-hidden">
                                    <div className="relative mx-auto aspect-square w-64 overflow-hidden rounded-lg border border-border">
                                        {!qrCodeSvg ? (
                                            <div className="absolute inset-0 z-10 flex aspect-square h-auto w-full animate-pulse items-center justify-center bg-background">
                                                <Spinner className="size-6" />
                                            </div>
                                        ) : (
                                            <div className="relative z-10 overflow-hidden border p-5">
                                                <div
                                                    dangerouslySetInnerHTML={{
                                                        __html: qrCodeSvg,
                                                    }}
                                                    className="flex aspect-square size-full items-center justify-center"
                                                    style={{
                                                        filter:
                                                            resolvedAppearance ===
                                                            'dark'
                                                                ? 'invert(1) brightness(1.5)'
                                                                : undefined,
                                                    }}
                                                />
                                            </div>
                                        )}
                                    </div>
                                </div>

                                <div className="flex w-full items-center space-x-5">
                                    <Button
                                        type="button"
                                        className="w-full"
                                        onClick={handleModalNextStep}
                                    >
                                        {modalConfig.buttonText}
                                    </Button>
                                </div>

                                <div className="relative flex w-full items-center justify-center">
                                    <div className="absolute inset-0 top-1/2 h-px w-full bg-border" />
                                    <span className="relative bg-card px-2 py-1 text-xs text-muted-foreground">
                                        or, enter the code manually
                                    </span>
                                </div>

                                <div className="flex w-full items-center justify-center space-x-2">
                                    <div className="flex w-full items-stretch overflow-hidden rounded-xl border border-border">
                                        {!manualSetupKey ? (
                                            <div className="flex h-full w-full items-center justify-center bg-muted p-3">
                                                <Spinner />
                                            </div>
                                        ) : (
                                            <>
                                                <input
                                                    type="text"
                                                    readOnly
                                                    aria-label="Manual two-factor setup key"
                                                    value={manualSetupKey}
                                                    className="h-full w-full bg-background p-3 font-mono text-sm text-foreground"
                                                />
                                                <button
                                                    type="button"
                                                    aria-label="Copy setup key"
                                                    onClick={() => {
                                                        void copyKey();
                                                    }}
                                                    className="relative block h-auto border-l border-border px-3 hover:bg-muted"
                                                >
                                                    {copied ? (
                                                        <Check className="size-4 text-green-500" />
                                                    ) : (
                                                        <Copy className="size-4" />
                                                    )}
                                                </button>
                                            </>
                                        )}
                                    </div>
                                </div>
                            </>
                        )
                    ) : (
                        <Form
                            action={routes.twoFactor.confirm()}
                            method="post"
                            transform={() => ({ code })}
                            resetOnError
                            onFinish={() => setCode('')}
                            onSuccess={() => handleOpenChange(false)}
                            className="w-full"
                        >
                            {({ errors: formErrors, processing }) => (
                                <div className="relative w-full space-y-3">
                                    <div className="flex w-full flex-col items-center justify-center space-y-3 py-2">
                                        <InputOTP
                                            id="totp-confirm-code"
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
                                        <InputError message={formErrors.code} />
                                    </div>

                                    <div className="flex w-full items-center gap-3">
                                        <Button
                                            type="button"
                                            variant="outline"
                                            className="flex-1"
                                            disabled={processing}
                                            onClick={() =>
                                                setShowVerificationStep(false)
                                            }
                                        >
                                            Back
                                        </Button>
                                        <Button
                                            type="submit"
                                            className="flex-1"
                                            disabled={
                                                processing || code.length < 6
                                            }
                                        >
                                            {processing && <Spinner />}
                                            Confirm
                                        </Button>
                                    </div>
                                </div>
                            )}
                        </Form>
                    )}
                </div>
            </DialogContent>
        </Dialog>
    );
}

export default TwoFactorSetupModal;
