export type InputErrorProps = {
    message?: string;
    className?: string;
};

export function InputError({ message, className }: InputErrorProps) {
    if (!message) {
        return null;
    }

    return (
        <div className={className}>
            <p className="text-sm text-red-600 dark:text-red-500">{message}</p>
        </div>
    );
}

export default InputError;
