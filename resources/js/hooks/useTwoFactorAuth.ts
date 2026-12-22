import { useHttp } from '@inertiajs/react';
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

export const useTwoFactorAuth = (): UseTwoFactorAuthReturn => {
    const http = useHttp();
    const [errors, setErrors] = useState<string[]>([]);
    const [manualSetupKey, setManualSetupKey] = useState<string | null>(null);
    const [qrCodeSvg, setQrCodeSvg] = useState<string | null>(null);
    const [recoveryCodesList, setRecoveryCodesList] = useState<string[]>([]);

    const clearErrors = useCallback((): void => {
        setErrors([]);
    }, []);

    const fetchQrCode = useCallback(async (): Promise<void> => {
        try {
            const { svg } = (await http.get(TWO_FACTOR_QR_CODE_URL)) as {
                svg: string;
                url: string;
            };

            setQrCodeSvg(svg);
        } catch {
            setErrors((prev) => [...prev, 'Failed to fetch QR code']);
            setQrCodeSvg(null);
        }
    }, [http]);

    const fetchSetupKey = useCallback(async (): Promise<void> => {
        try {
            const { secretKey: key } = (await http.get(
                TWO_FACTOR_SECRET_KEY_URL,
            )) as {
                secretKey: string;
            };

            setManualSetupKey(key);
        } catch {
            setErrors((prev) => [...prev, 'Failed to fetch a setup key']);
            setManualSetupKey(null);
        }
    }, [http]);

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
            const codes = (await http.get(
                TWO_FACTOR_RECOVERY_CODES_URL,
            )) as string[];

            setRecoveryCodesList(codes);
        } catch {
            setErrors((prev) => [...prev, 'Failed to fetch recovery codes']);
            setRecoveryCodesList([]);
        }
    }, [clearErrors, http]);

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
