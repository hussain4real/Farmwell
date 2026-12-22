import { useCallback, useMemo, useState } from 'react';

type ReviewableSummary = {
    id: number;
    status: string;
    final_text: string | null;
    generated_text: string | null;
};

export function useSummaryReviewText(summaries: ReviewableSummary[]) {
    const [edits, setEdits] = useState<Record<number, string>>({});

    const texts = useMemo<Record<number, string>>(() => {
        const merged: Record<number, string> = { ...edits };

        for (const item of summaries) {
            if (item.status === 'draft' && !(item.id in merged)) {
                merged[item.id] = item.final_text ?? item.generated_text ?? '';
            }
        }

        return merged;
    }, [edits, summaries]);

    const setText = useCallback((id: number, value: string) => {
        setEdits((current) => ({ ...current, [id]: value }));
    }, []);

    return { texts, setText, setTexts: setEdits };
}
