import { Form, Head, setLayoutProps } from '@inertiajs/react';
import { useEffect, useState } from 'react';
import { InputError } from '@/components/common/InputError';
import { NationalPhoneInput } from '@/components/common/NationalPhoneInput';
import { TextLink } from '@/components/common/TextLink';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import {
    InputOTP,
    InputOTPGroup,
    InputOTPSlot,
} from '@/components/ui/input-otp';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';

type PhoneLoginProps = {
    invite: string | null;
    teamName: string | null;
    awaitingCode: boolean;
    codeLifetimeMinutes: number;
    callingCode: string;
    pilot: boolean;
    emailSignInAllowed: boolean;
    countries: Record<string, string>;
};

const CODE_LENGTH = 6;

export default function PhoneLogin({
    invite,
    teamName,
    awaitingCode,
    codeLifetimeMinutes,
    callingCode,
    emailSignInAllowed,
    countries,
}: PhoneLoginProps) {
    const [requestAnother, setRequestAnother] = useState(false);
    const [phoneComplete, setPhoneComplete] = useState(false);
    const [phone, setPhone] = useState('');
    const [otp, setOtp] = useState('');

    useEffect(() => {
        setLayoutProps({
            title: 'Sign in with your phone',
            description: teamName
                ? `Accept your invitation to join ${teamName}`
                : 'Enter your mobile number to receive a one-time SMS code',
        });
    }, [teamName]);

    const showSendForm = !awaitingCode || requestAnother;

    return (
        <div className="grid gap-5">
            <Head title="Phone sign-in" />

            {teamName && (
                <p className="text-center text-sm text-muted-foreground">
                    You&apos;ve been invited to join{' '}
                    <strong className="text-foreground">{teamName}</strong>.
                </p>
            )}

            {showSendForm ? (
                <Form
                    action={routes.phoneLogin.send()}
                    method="post"
                    transform={(data) => ({
                        ...data,
                        phone,
                        ...(invite ? { invite } : {}),
                    })}
                    onSuccess={() => {
                        setRequestAnother(false);
                        setOtp('');
                    }}
                    className="grid gap-3"
                >
                    {({ errors, processing }) => (
                        <>
                            {invite && (
                                <input
                                    type="hidden"
                                    name="invite"
                                    value={invite}
                                />
                            )}
                            <NationalPhoneInput
                                key={callingCode}
                                id="phone"
                                callingCode={callingCode}
                                onValidityChange={setPhoneComplete}
                                onChange={setPhone}
                            />
                            <InputError
                                message={errors.phone || errors.service}
                            />
                            <Button
                                type="submit"
                                disabled={processing || !phoneComplete}
                            >
                                {processing && <Spinner />}
                                Send sign-in code
                            </Button>
                        </>
                    )}
                </Form>
            ) : (
                <>
                    <p className="text-sm text-muted-foreground">
                        If your number is eligible, you’ll receive a six-digit
                        code. It expires in {codeLifetimeMinutes} minutes.
                    </p>
                    <Form
                        action={routes.phoneLogin.verify()}
                        method="post"
                        transform={(data) => ({
                            ...data,
                            otp,
                        })}
                        onError={() => setOtp('')}
                        className="grid gap-3"
                    >
                        {({ errors, processing }) => (
                            <>
                                {invite && (
                                    <div className="grid gap-2">
                                        <Label htmlFor="name">Your name</Label>
                                        <Input
                                            id="name"
                                            name="name"
                                            autoComplete="name"
                                            maxLength={255}
                                            required
                                        />
                                        <InputError message={errors.name} />
                                    </div>
                                )}

                                <div className="grid gap-2">
                                    <Label htmlFor="otp">SMS code</Label>
                                    <div className="flex justify-center">
                                        <InputOTP
                                            id="otp"
                                            value={otp}
                                            onChange={setOtp}
                                            inputMode="numeric"
                                            autoComplete="one-time-code"
                                            pattern="^[0-9]*$"
                                            minLength={CODE_LENGTH}
                                            maxLength={CODE_LENGTH}
                                            pasteTransformer={(text) =>
                                                (text ?? '').replace(/\D/g, '')
                                            }
                                            aria-invalid={Boolean(errors.otp)}
                                            aria-describedby="otp-error"
                                            required
                                        >
                                            <InputOTPGroup>
                                                {Array.from(
                                                    { length: CODE_LENGTH },
                                                    (_, idx) => (
                                                        <InputOTPSlot
                                                            key={idx}
                                                            index={idx}
                                                            className="size-11 text-lg tabular-nums"
                                                        />
                                                    ),
                                                )}
                                            </InputOTPGroup>
                                        </InputOTP>
                                    </div>
                                    <InputError
                                        message={errors.otp || errors.service}
                                    />
                                </div>

                                <Button
                                    type="submit"
                                    disabled={
                                        processing || otp.length !== CODE_LENGTH
                                    }
                                >
                                    {processing && <Spinner />}
                                    {invite
                                        ? 'Verify and join farm'
                                        : 'Verify and sign in'}
                                </Button>
                            </>
                        )}
                    </Form>
                    <Button
                        type="button"
                        variant="outline"
                        onClick={() => setRequestAnother(true)}
                    >
                        Request another code
                    </Button>
                </>
            )}

            {!invite && !awaitingCode && (
                <div className="flex flex-col items-center gap-1.5 text-center text-sm">
                    {Object.entries(countries).map(([region, prefix]) =>
                        prefix !== callingCode ? (
                            <TextLink
                                key={region}
                                href={routes.phoneLogin.show({
                                    country: region,
                                })}
                            >
                                Use a {region === 'QA' ? 'Qatari' : 'Nigerian'}{' '}
                                number ({prefix})
                            </TextLink>
                        ) : null,
                    )}
                </div>
            )}

            {emailSignInAllowed && (
                <div className="flex flex-col items-center gap-2 border-t pt-4 text-center text-sm text-muted-foreground">
                    <TextLink href={routes.login({ method: 'email' })}>
                        Sign in with email
                    </TextLink>
                    {!invite && (
                        <p>
                            New to Farmwell?{' '}
                            <TextLink href={routes.register()}>
                                Create an account
                            </TextLink>
                        </p>
                    )}
                </div>
            )}
        </div>
    );
}
