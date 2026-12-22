import { useCallback, useEffect, useState } from 'react';

type ReviewableSummary = {
    id: number;
    status: string;
    final_text: string | null;
    generated_text: string | null;
};

export function useSummaryReviewText(summaries: ReviewableSummary[]) {
    const [texts, setTexts] = useState<Record<number, string>>({});

    useEffect(() => {
        setTexts((current) => {
            let changed = false;
            let next = current;

            for (const item of summaries) {
                if (item.status === 'draft' && !(item.id in current)) {
                    if (!changed) {
                        next = { ...current };
                        changed = true;
                    }

                    next[item.id] =
                        item.final_text ?? item.generated_text ?? '';
                }
            }

            return next;
        });
    }, [summaries]);

    const setText = useCallback((id: number, value: string) => {
        setTexts((current) => ({ ...current, [id]: value }));
    }, []);

    return { texts, setText, setTexts };
}
