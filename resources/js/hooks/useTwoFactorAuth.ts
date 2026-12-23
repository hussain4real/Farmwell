import { useCallback, useState } from 'react';

export type UseTwoFactorAuthReturn = {
    qrCodeSvg: string | null;
    manualSetupKey: string | null;
    recoveryCodesList: string[];
    errors: string[];
    hasSetupData: boolean;
    clearSetupData: () => void;
    clearErrors: () => void;
    clearTwoFactorAuthData: () => void;
    fetchQrCode: () => Promise<void>;
    fetchSetupKey: () => Promise<void>;
    fetchSetupData: () => Promise<void>;
    fetchRecoveryCodes: () => Promise<void>;
};

const TWO_FACTOR_QR_CODE_URL = '/user/two-factor-qr-code';
const TWO_FACTOR_SECRET_KEY_URL = '/user/two-factor-secret-key';
const TWO_FACTOR_RECOVERY_CODES_URL = '/user/two-factor-recovery-codes';

async function fetchJson<T>(url: string): Promise<T> {
    const response = await fetch(url, {
        credentials: 'same-origin',
        headers: {
            Accept: 'application/json',
            'X-Requested-With': 'XMLHttpRequest',
        },
    });

    if (!response.ok) {
        throw new Error(`Request failed with status ${response.status}`);
    }

    return (await response.json()) as T;
}

export const useTwoFactorAuth = (): UseTwoFactorAuthReturn => {
    const [errors, setErrors] = useState<string[]>([]);
    const [manualSetupKey, setManualSetupKey] = useState<string | null>(null);
    const [qrCodeSvg, setQrCodeSvg] = useState<string | null>(null);
    const [recoveryCodesList, setRecoveryCodesList] = useState<string[]>([]);

    const clearErrors = useCallback((): void => {
        setErrors([]);
    }, []);

    const fetchQrCode = useCallback(async (): Promise<void> => {
        try {
            const data = await fetchJson<{
                svg?: string;
                url?: string;
            }>(TWO_FACTOR_QR_CODE_URL);

            if (typeof data?.svg !== 'string') {
                throw new Error('QR code unavailable');
            }

            setQrCodeSvg(data.svg);
        } catch {
            setErrors((prev) => [...prev, 'Failed to fetch QR code']);
            setQrCodeSvg(null);
        }
    }, []);

    const fetchSetupKey = useCallback(async (): Promise<void> => {
        try {
            const data = await fetchJson<{
                secretKey?: string;
            }>(TWO_FACTOR_SECRET_KEY_URL);

            if (typeof data?.secretKey !== 'string') {
                throw new Error('Setup key unavailable');
            }

            setManualSetupKey(data.secretKey);
        } catch {
            setErrors((prev) => [...prev, 'Failed to fetch a setup key']);
            setManualSetupKey(null);
        }
    }, []);

    const clearSetupData = useCallback((): void => {
        setManualSetupKey(null);
        setQrCodeSvg(null);
        clearErrors();
    }, [clearErrors]);

    const clearTwoFactorAuthData = useCallback((): void => {
        clearSetupData();
        clearErrors();
        setRecoveryCodesList([]);
    }, [clearErrors, clearSetupData]);

    const fetchRecoveryCodes = useCallback(async (): Promise<void> => {
        try {
            clearErrors();
            const codes = await fetchJson<unknown>(
                TWO_FACTOR_RECOVERY_CODES_URL,
            );

            setRecoveryCodesList(
                Array.isArray(codes)
                    ? codes.filter(
                          (code): code is string => typeof code === 'string',
                      )
                    : [],
            );
        } catch {
            setErrors((prev) => [...prev, 'Failed to fetch recovery codes']);
            setRecoveryCodesList([]);
        }
    }, [clearErrors]);

    const fetchSetupData = useCallback(async (): Promise<void> => {
        try {
            clearErrors();
            await Promise.all([fetchQrCode(), fetchSetupKey()]);
        } catch {
            setQrCodeSvg(null);
            setManualSetupKey(null);
        }
    }, [clearErrors, fetchQrCode, fetchSetupKey]);

    const hasSetupData = qrCodeSvg !== null && manualSetupKey !== null;

    return {
        qrCodeSvg,
        manualSetupKey,
        recoveryCodesList,
        errors,
        hasSetupData,
        clearSetupData,
        clearErrors,
        clearTwoFactorAuthData,
        fetchQrCode,
        fetchSetupKey,
        fetchSetupData,
        fetchRecoveryCodes,
    };
};
