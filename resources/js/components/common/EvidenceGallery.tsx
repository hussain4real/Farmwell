import {
    ChevronLeft,
    ChevronRight,
    Download,
    Paperclip,
    X,
    ZoomIn,
    ZoomOut,
} from 'lucide-react';
import type { KeyboardEvent } from 'react';
import {
    useCallback,
    useEffect,
    useId,
    useMemo,
    useRef,
    useState,
} from 'react';
import { usePhotoZoom } from '@/hooks/usePhotoZoom';
import { cn } from '@/lib/utils';

export type EvidenceGalleryItem = {
    id: number;
    fileName: string;
    caption?: string | null;
    downloadUrl: string;
    thumbnailUrl?: string | null;
    previewUrl?: string | null;
};

export type EvidenceGalleryProps = {
    items: EvidenceGalleryItem[];
    dialogTitle?: string;
    compact?: boolean;
};

const panKeys = new Map<string, [number, number]>([
    ['ArrowLeft', [64, 0]],
    ['ArrowRight', [-64, 0]],
    ['ArrowUp', [0, 64]],
    ['ArrowDown', [0, -64]],
]);

export function EvidenceGallery({
    items,
    dialogTitle = 'Shared photos',
    compact = false,
}: EvidenceGalleryProps) {
    const viewerRef = useRef<HTMLDialogElement | null>(null);
    const trackRef = useRef<HTMLDivElement | null>(null);
    const scrollDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(
        null,
    );
    const titleId = useId();
    const [photoIndex, setPhotoIndex] = useState<number | null>(null);
    const [loadedPreviews, setLoadedPreviews] = useState<Set<number>>(
        () => new Set(),
    );

    const photos = useMemo(
        () =>
            items.filter(
                (file): file is EvidenceGalleryItem & { previewUrl: string } =>
                    typeof file.previewUrl === 'string' &&
                    file.previewUrl.length > 0,
            ),
        [items],
    );

    const photo = photoIndex !== null ? photos[photoIndex] : undefined;

    const getActiveImage = useCallback((): HTMLImageElement | null => {
        if (photoIndex === null || !trackRef.current) {
            return null;
        }

        const slide = trackRef.current.children[photoIndex];

        return slide?.querySelector('img[data-preview="true"]') ?? null;
    }, [photoIndex]);

    const zoom = usePhotoZoom(getActiveImage);
    const {
        zoomed,
        canZoomIn,
        transform,
        reset,
        zoomBy,
        panBy,
        onContactsChanged,
        onTouchMove,
        onTouchCancel,
    } = zoom;

    useEffect(() => {
        reset();
    }, [photoIndex, reset]);

    useEffect(() => {
        return () => {
            if (scrollDebounceRef.current) {
                clearTimeout(scrollDebounceRef.current);
            }
        };
    }, []);

    const syncPhoto = useCallback(() => {
        const scroller = trackRef.current;

        if (!scroller) {
            return;
        }

        const bounds = scroller.getBoundingClientRect();
        const center = (bounds.left + bounds.right) / 2;
        const index = Array.from(scroller.children).findIndex((slide) => {
            const position = slide.getBoundingClientRect();

            return position.left <= center && position.right > center;
        });

        if (index >= 0) {
            setPhotoIndex(index);
        }
    }, []);

    const scrollToPhoto = useCallback(
        (index: number) => {
            const scroller = trackRef.current;
            const slide = scroller?.children[index];

            if (!scroller || !slide) {
                return;
            }

            scroller.scrollBy({
                left:
                    slide.getBoundingClientRect().left -
                    scroller.getBoundingClientRect().left,
                behavior: 'instant',
            });
            syncPhoto();
        },
        [syncPhoto],
    );

    const handleScroll = useCallback(() => {
        if (!trackRef.current || 'onscrollend' in trackRef.current) {
            return;
        }

        if (scrollDebounceRef.current) {
            clearTimeout(scrollDebounceRef.current);
        }

        scrollDebounceRef.current = setTimeout(syncPhoto, 120);
    }, [syncPhoto]);

    useEffect(() => {
        const scroller = trackRef.current;

        if (!scroller) {
            return;
        }

        scroller.addEventListener('scrollend', syncPhoto);

        return () => {
            scroller.removeEventListener('scrollend', syncPhoto);
        };
    }, [photoIndex, syncPhoto]);

    const handleTrackKeydown = (event: KeyboardEvent<HTMLDivElement>) => {
        if (event.target !== event.currentTarget) {
            return;
        }

        const offset = panKeys.get(event.key);

        if (zoomed && offset) {
            event.preventDefault();
            panBy(offset[0], offset[1]);
        } else if (
            photoIndex !== null &&
            (event.key === 'ArrowLeft' || event.key === 'ArrowRight')
        ) {
            event.preventDefault();
            scrollToPhoto(photoIndex + (event.key === 'ArrowLeft' ? -1 : 1));
        }
    };

    const markLoaded = (id: number) => {
        setLoadedPreviews((prev) => {
            if (prev.has(id)) {
                return prev;
            }

            const next = new Set(prev);
            next.add(id);

            return next;
        });
    };

    const openPhoto = (photoId: number) => {
        const index = photos.findIndex((file) => file.id === photoId);

        if (index < 0) {
            return;
        }

        setPhotoIndex(index);
        requestAnimationFrame(() => {
            viewerRef.current?.showModal();
            scrollToPhoto(index);
        });
    };

    return (
        <div>
            <ul className="flex flex-wrap gap-2">
                {items.map((file) => (
                    <li key={file.id} className="max-w-full min-w-0">
                        {file.previewUrl ? (
                            <button
                                type="button"
                                aria-haspopup="dialog"
                                aria-label={`View photo: ${file.caption ? `${file.caption} (${file.fileName})` : file.fileName}`}
                                className={cn(
                                    'inline-flex max-w-full flex-col overflow-hidden rounded-md border text-start text-sm hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring',
                                    compact ? 'w-28' : 'w-36',
                                )}
                                onClick={() => openPhoto(file.id)}
                            >
                                <img
                                    src={file.thumbnailUrl ?? file.previewUrl}
                                    alt=""
                                    loading="lazy"
                                    decoding="async"
                                    className="aspect-[4/3] w-full bg-muted object-cover"
                                />
                                <span
                                    className="w-full truncate px-2 py-1.5 text-xs text-muted-foreground"
                                    title={file.caption || file.fileName}
                                >
                                    {file.caption || file.fileName}
                                </span>
                            </button>
                        ) : (
                            <a
                                href={file.downloadUrl}
                                className="inline-flex max-w-full items-center gap-2 rounded-md border px-3 py-2 text-sm hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
                            >
                                <Paperclip
                                    aria-hidden="true"
                                    className="size-4 shrink-0"
                                />
                                <span className="break-all">
                                    {file.fileName}
                                </span>
                            </a>
                        )}
                    </li>
                ))}
            </ul>

            <dialog
                ref={viewerRef}
                aria-labelledby={titleId}
                className="fixed inset-0 m-0 h-screen max-h-none w-full max-w-none overflow-hidden overscroll-contain bg-neutral-950 text-white backdrop:overflow-hidden backdrop:overscroll-contain backdrop:bg-black supports-[height:100dvh]:h-dvh"
                onClose={() => setPhotoIndex(null)}
            >
                {photo && photoIndex !== null && (
                    <div className="grid h-full grid-rows-[auto_minmax(0,1fr)_auto]">
                        <header className="flex items-center justify-between gap-3 px-3 pt-[max(0.5rem,env(safe-area-inset-top))] pb-2 sm:px-6">
                            <h2 id={titleId} className="sr-only">
                                {dialogTitle}
                            </h2>
                            <form method="dialog">
                                <button
                                    type="submit"
                                    aria-label="Close photo viewer"
                                    autoFocus
                                    className="inline-flex size-11 items-center justify-center rounded-full bg-white/10 hover:bg-white/20 focus-visible:outline-2 focus-visible:outline-offset-2"
                                >
                                    <X aria-hidden="true" className="size-5" />
                                </button>
                            </form>
                            <p
                                role="status"
                                className="text-sm text-neutral-200 tabular-nums"
                            >
                                Photo {photoIndex + 1} of {photos.length}
                            </p>
                            <a
                                href={photo.downloadUrl}
                                download={photo.fileName}
                                className="inline-flex min-h-11 items-center gap-2 rounded-full bg-white/10 px-3 text-sm font-medium hover:bg-white/20 focus-visible:outline-2 focus-visible:outline-offset-2"
                            >
                                <Download
                                    aria-hidden="true"
                                    className="size-4"
                                />
                                Download
                            </a>
                        </header>

                        <div
                            ref={trackRef}
                            role="region"
                            aria-label={dialogTitle}
                            aria-roledescription="carousel"
                            tabIndex={0}
                            className={cn(
                                'flex min-h-0 min-w-0 snap-x snap-mandatory [scrollbar-width:none] overflow-y-hidden overscroll-contain focus-visible:outline-2 focus-visible:-outline-offset-2',
                                zoomed
                                    ? 'touch-none overflow-x-hidden'
                                    : 'touch-pan-x overflow-x-auto',
                            )}
                            onScroll={handleScroll}
                            onKeyDown={handleTrackKeydown}
                            onTouchStart={onContactsChanged}
                            onTouchMove={onTouchMove}
                            onTouchEnd={onContactsChanged}
                            onTouchCancel={onTouchCancel}
                        >
                            {photos.map((image, index) => {
                                const isLoaded = loadedPreviews.has(image.id);

                                return (
                                    <div
                                        key={image.id}
                                        role="group"
                                        aria-roledescription="slide"
                                        aria-label={`${index + 1} of ${photos.length}`}
                                        className="relative grid w-full shrink-0 snap-center snap-always place-items-center overflow-hidden"
                                    >
                                        {image.thumbnailUrl && !isLoaded && (
                                            <img
                                                src={image.thumbnailUrl}
                                                alt=""
                                                aria-hidden="true"
                                                draggable={false}
                                                className="pointer-events-none absolute inset-0 h-full w-full object-contain opacity-65 blur-sm select-none"
                                            />
                                        )}
                                        <img
                                            data-preview="true"
                                            src={image.previewUrl}
                                            alt={
                                                image.caption || image.fileName
                                            }
                                            loading={
                                                index === photoIndex
                                                    ? 'eager'
                                                    : 'lazy'
                                            }
                                            decoding="async"
                                            draggable={false}
                                            className={cn(
                                                'relative h-full min-h-0 w-full object-contain transition-opacity duration-200 select-none',
                                                image.thumbnailUrl && !isLoaded
                                                    ? 'opacity-0'
                                                    : 'opacity-100',
                                            )}
                                            style={
                                                index === photoIndex &&
                                                transform
                                                    ? { transform }
                                                    : undefined
                                            }
                                            onLoad={() => markLoaded(image.id)}
                                        />
                                    </div>
                                );
                            })}
                        </div>

                        <footer className="space-y-1 px-3 pt-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] text-center sm:px-6">
                            <div className="flex min-w-0 items-center justify-between gap-3">
                                <p
                                    className="truncate text-start text-sm text-neutral-200"
                                    title={photo.caption || photo.fileName}
                                >
                                    {photo.caption || photo.fileName}
                                </p>
                                <div
                                    role="group"
                                    aria-label="Photo zoom"
                                    className="flex shrink-0 gap-2"
                                >
                                    <button
                                        type="button"
                                        aria-label="Zoom out"
                                        aria-disabled={!zoomed}
                                        className="inline-flex size-11 items-center justify-center rounded-full bg-white/10 hover:bg-white/20 focus-visible:outline-2 aria-disabled:opacity-40"
                                        onClick={() => zoomBy(1 / 1.5)}
                                    >
                                        <ZoomOut
                                            aria-hidden="true"
                                            className="size-5"
                                        />
                                    </button>
                                    <button
                                        type="button"
                                        aria-label="Zoom in"
                                        aria-disabled={!canZoomIn}
                                        className="inline-flex size-11 items-center justify-center rounded-full bg-white/10 hover:bg-white/20 focus-visible:outline-2 aria-disabled:opacity-40"
                                        onClick={() => zoomBy(1.5)}
                                    >
                                        <ZoomIn
                                            aria-hidden="true"
                                            className="size-5"
                                        />
                                    </button>
                                </div>
                            </div>
                            {photos.length > 1 && (
                                <nav
                                    aria-label="Photo navigation"
                                    className="flex items-center justify-center gap-2"
                                >
                                    <button
                                        type="button"
                                        aria-label="Previous photo"
                                        aria-disabled={photoIndex === 0}
                                        className="inline-flex size-11 items-center justify-center rounded-full bg-white/10 hover:bg-white/20 focus-visible:outline-2 aria-disabled:opacity-40"
                                        onClick={() =>
                                            scrollToPhoto(photoIndex - 1)
                                        }
                                    >
                                        <ChevronLeft
                                            aria-hidden="true"
                                            className="size-5"
                                        />
                                    </button>
                                    {photos.map((image, index) => (
                                        <button
                                            key={image.id}
                                            type="button"
                                            aria-label={`Go to photo ${index + 1}`}
                                            aria-current={
                                                index === photoIndex
                                                    ? 'true'
                                                    : undefined
                                            }
                                            className="group grid size-9 place-items-center rounded-full focus-visible:outline-2"
                                            onClick={() => scrollToPhoto(index)}
                                        >
                                            <span
                                                aria-hidden="true"
                                                className="size-2 rounded-full bg-white/35 group-hover:bg-white/65 group-aria-[current=true]:bg-white"
                                            />
                                        </button>
                                    ))}
                                    <button
                                        type="button"
                                        aria-label="Next photo"
                                        aria-disabled={
                                            photoIndex === photos.length - 1
                                        }
                                        className="inline-flex size-11 items-center justify-center rounded-full bg-white/10 hover:bg-white/20 focus-visible:outline-2 aria-disabled:opacity-40"
                                        onClick={() =>
                                            scrollToPhoto(photoIndex + 1)
                                        }
                                    >
                                        <ChevronRight
                                            aria-hidden="true"
                                            className="size-5"
                                        />
                                    </button>
                                </nav>
                            )}
                        </footer>
                    </div>
                )}
            </dialog>
        </div>
    );
}

export default EvidenceGallery;
