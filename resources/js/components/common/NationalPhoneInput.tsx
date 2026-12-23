import { useEffect, useMemo, useState } from 'react';
import { Input } from '@/components/ui/input';
import {
    InputOTP,
    InputOTPGroup,
    InputOTPSlot,
} from '@/components/ui/input-otp';
import { Label } from '@/components/ui/label';
import {
    internationalPhoneNumber,
    nationalNumberLength,
    pastedNationalDigits,
} from '@/lib/phoneNumber';

export type NationalPhoneInputProps = {
    id: string;
    callingCode: string;
    name?: string;
    onValidityChange?: (valid: boolean) => void;
    onChange?: (phone: string) => void;
};

export function NationalPhoneInput({
    id,
    callingCode,
    name = 'phone',
    onValidityChange,
    onChange,
}: NationalPhoneInputProps) {
    const [national, setNational] = useState('');
    const length = useMemo(
        () => nationalNumberLength(callingCode),
        [callingCode],
    );
    const phone = useMemo(
        () => internationalPhoneNumber(callingCode, national),
        [callingCode, national],
    );
    const isValid = length ? national.length === length : Boolean(phone);

    useEffect(() => {
        onValidityChange?.(isValid);
    }, [isValid, onValidityChange]);

    useEffect(() => {
        onChange?.(phone);
    }, [onChange, phone]);

    return (
        <div className="grid gap-2">
            <Label htmlFor={id}>Mobile number</Label>
            <div className="flex min-w-0 items-center gap-1.5" dir="ltr">
                <span
                    id={`${id}-prefix`}
                    className="rounded-md border bg-muted px-3 py-2 text-sm tabular-nums"
                    dir="ltr"
                >
                    <span className="sr-only">Country calling code </span>
                    {callingCode}
                </span>
                {length ? (
                    <InputOTP
                        id={id}
                        value={national}
                        onChange={setNational}
                        aria-describedby={`${id}-prefix ${id}-hint`}
                        inputMode="numeric"
                        autoComplete="tel-national"
                        pattern="^[1-9][0-9]*$"
                        maxLength={length}
                        minLength={length}
                        pasteTransformer={(text) =>
                            pastedNationalDigits(callingCode, text)
                        }
                        pushPasswordManagerStrategy="none"
                        containerClassName="min-w-0 flex-1"
                        required
                    >
                        <InputOTPGroup className="w-full">
                            {Array.from({ length }, (_, index) => (
                                <InputOTPSlot
                                    key={index}
                                    index={index}
                                    className="h-11 min-w-0 flex-1 border-input text-base tabular-nums"
                                />
                            ))}
                        </InputOTPGroup>
                    </InputOTP>
                ) : (
                    <Input
                        id={id}
                        value={national}
                        onChange={(event) => setNational(event.target.value)}
                        aria-describedby={`${id}-prefix`}
                        type="tel"
                        inputMode="tel"
                        autoComplete="tel-national"
                        dir="ltr"
                        required
                    />
                )}
            </div>
            {length && (
                <p id={`${id}-hint`} className="text-sm text-muted-foreground">
                    Enter {length} digits after {callingCode}.
                </p>
            )}
            <input type="hidden" name={name} value={phone} />
        </div>
    );
}

export default NationalPhoneInput;
