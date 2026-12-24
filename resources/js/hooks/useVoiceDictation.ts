import {
    useCallback,
    useEffect,
    useRef,
    useState,
    useSyncExternalStore,
} from 'react';
import {
    mapVoiceDictationError,
    mergeDictationTranscript,
} from '@/lib/assistantUi';

interface SpeechRecognitionAlternativeLike {
    transcript: string;
}

interface SpeechRecognitionResultLike {
    readonly length: number;
    [index: number]: SpeechRecognitionAlternativeLike;
}

interface SpeechRecognitionResultListLike {
    readonly length: number;
    [index: number]: SpeechRecognitionResultLike;
}

interface SpeechRecognitionEventLike {
    results: SpeechRecognitionResultListLike;
}

interface SpeechRecognitionErrorEventLike {
    error: string;
}

interface SpeechRecognitionLike {
    lang: string;
    interimResults: boolean;
    continuous: boolean;
    onresult: ((event: SpeechRecognitionEventLike) => void) | null;
    onerror: ((event: SpeechRecognitionErrorEventLike) => void) | null;
    onend: (() => void) | null;
    start(): void;
    stop(): void;
    abort(): void;
}

type SpeechRecognitionConstructor = new () => SpeechRecognitionLike;

type WindowWithSpeechRecognition = Window & {
    SpeechRecognition?: SpeechRecognitionConstructor;
    webkitSpeechRecognition?: SpeechRecognitionConstructor;
};

const emptySubscribe = () => () => {};

export function getSpeechRecognitionConstructor(): SpeechRecognitionConstructor | null {
    if (typeof window === 'undefined') {
        return null;
    }

    const speechWindow = window as WindowWithSpeechRecognition;

    return (
        speechWindow.SpeechRecognition ??
        speechWindow.webkitSpeechRecognition ??
        null
    );
}

export type UseVoiceDictationOptions = {
    value: string;
    disabled?: boolean;
    onTranscript: (nextValue: string) => void;
};

export type UseVoiceDictationResult = {
    isSupported: boolean;
    isListening: boolean;
    error: string | null;
    start: () => void;
    stop: () => void;
    toggle: () => void;
    clearError: () => void;
};

export function useVoiceDictation({
    value,
    disabled = false,
    onTranscript,
}: UseVoiceDictationOptions): UseVoiceDictationResult {
    const isSupported = useSyncExternalStore(
        emptySubscribe,
        () => getSpeechRecognitionConstructor() !== null,
        () => false,
    );
    const [isListening, setIsListening] = useState(false);
    const [error, setError] = useState<string | null>(null);

    const valueRef = useRef(value);
    const disabledRef = useRef(disabled);
    const onTranscriptRef = useRef(onTranscript);
    const recognitionRef = useRef<SpeechRecognitionLike | null>(null);
    const baseTextRef = useRef('');

    useEffect(() => {
        valueRef.current = value;
    }, [value]);

    useEffect(() => {
        disabledRef.current = disabled;
    }, [disabled]);

    useEffect(() => {
        onTranscriptRef.current = onTranscript;
    }, [onTranscript]);

    const stop = useCallback((): void => {
        const recognition = recognitionRef.current;

        if (recognition) {
            recognition.onresult = null;
            recognition.onerror = null;
            recognition.onend = null;

            try {
                recognition.stop();
            } catch {
                // Recognition may already have stopped.
            }

            recognitionRef.current = null;
        }

        setIsListening(false);
    }, []);

    const start = useCallback((): void => {
        if (disabled || !isSupported) {
            return;
        }

        if (recognitionRef.current) {
            stop();

            return;
        }

        const RecognitionCtor = getSpeechRecognitionConstructor();

        if (!RecognitionCtor) {
            return;
        }

        const recognition = new RecognitionCtor();
        recognition.lang =
            (typeof navigator !== 'undefined' && navigator.language) || 'en-US';
        recognition.interimResults = true;
        recognition.continuous = false;

        baseTextRef.current = valueRef.current;
        setError(null);
        recognitionRef.current = recognition;
        setIsListening(true);

        recognition.onresult = (event) => {
            if (recognitionRef.current !== recognition || disabledRef.current) {
                return;
            }

            const chunks: string[] = [];

            for (let i = 0; i < event.results.length; i += 1) {
                const transcript = event.results[i]?.[0]?.transcript ?? '';

                if (transcript) {
                    chunks.push(transcript);
                }
            }

            const combined = chunks.join(' ').replace(/\s+/g, ' ').trim();

            if (combined) {
                onTranscriptRef.current(
                    mergeDictationTranscript(baseTextRef.current, combined),
                );
            }
        };

        recognition.onerror = (event) => {
            if (recognitionRef.current !== recognition) {
                return;
            }

            recognition.onresult = null;
            recognition.onerror = null;
            recognition.onend = null;
            recognitionRef.current = null;
            setIsListening(false);
            setError(mapVoiceDictationError(event.error));
        };

        recognition.onend = () => {
            if (recognitionRef.current !== recognition) {
                return;
            }

            recognition.onresult = null;
            recognition.onerror = null;
            recognition.onend = null;
            recognitionRef.current = null;
            setIsListening(false);
        };

        try {
            recognition.start();
        } catch {
            recognition.onresult = null;
            recognition.onerror = null;
            recognition.onend = null;
            recognitionRef.current = null;
            setIsListening(false);
            setError('Unable to start voice dictation. Try again.');
        }
    }, [disabled, isSupported, stop]);

    const toggle = useCallback((): void => {
        if (isListening) {
            stop();
        } else {
            start();
        }
    }, [isListening, start, stop]);

    const clearError = useCallback((): void => {
        setError(null);
    }, []);

    useEffect(() => {
        const recognition = recognitionRef.current;

        if (!disabled || !recognition) {
            return;
        }

        recognition.onresult = null;
        recognition.onerror = null;

        try {
            recognition.abort();
        } catch {
            recognition.onend = null;
            recognitionRef.current = null;
            // Recognition may already have ended.
        }
    }, [disabled]);

    useEffect(() => {
        return () => {
            const recognition = recognitionRef.current;

            if (recognition) {
                recognition.onresult = null;
                recognition.onerror = null;
                recognition.onend = null;

                try {
                    recognition.abort();
                } catch {
                    // Ignore cleanup errors.
                }

                recognitionRef.current = null;
            }
        };
    }, []);

    return {
        isSupported,
        isListening,
        error,
        start,
        stop,
        toggle,
        clearError,
    };
}
