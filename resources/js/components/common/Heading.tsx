export type HeadingProps = {
    title: string;
    description?: string;
    variant?: 'default' | 'small';
};

export function Heading({
    title,
    description,
    variant = 'default',
}: HeadingProps) {
    const isSmall = variant === 'small';

    return (
        <header
            className={
                isSmall
                    ? undefined
                    : 'space-y-2 rounded-2xl bg-[#214d40] px-6 py-6 text-white sm:px-8 sm:py-8 dark:bg-[#194438]'
            }
        >
            {isSmall ? (
                <h2 className="mb-0.5 text-base font-semibold">{title}</h2>
            ) : (
                <h1 className="text-2xl font-semibold tracking-tight sm:text-3xl">
                    {title}
                </h1>
            )}
            {description && (
                <p
                    className={
                        isSmall
                            ? 'text-sm text-muted-foreground'
                            : 'max-w-3xl text-sm leading-6 text-[#d6e8de]'
                    }
                >
                    {description}
                </p>
            )}
        </header>
    );
}

export default Heading;
