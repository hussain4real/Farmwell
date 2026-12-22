import { AlertCircle } from 'lucide-react';
import { useMemo } from 'react';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';

export type AlertErrorProps = {
    errors: string[];
    title?: string;
};

export function AlertError({
    errors,
    title = 'Something went wrong.',
}: AlertErrorProps) {
    const uniqueErrors = useMemo(() => Array.from(new Set(errors)), [errors]);

    return (
        <Alert variant="destructive">
            <AlertCircle className="size-4" />
            <AlertTitle>{title}</AlertTitle>
            <AlertDescription>
                <ul className="list-inside list-disc text-sm">
                    {uniqueErrors.map((error, index) => (
                        <li key={index}>{error}</li>
                    ))}
                </ul>
            </AlertDescription>
        </Alert>
    );
}

export default AlertError;
