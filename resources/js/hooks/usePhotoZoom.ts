import type { TouchEvent as ReactTouchEvent } from 'react';
import { useCallback, useRef, useState } from 'react';

type Point = { x: number; y: number };
type PhotoView = Point & { scale: number };
type TouchLike = { clientX: number; clientY: number };
type Gesture =
    | { kind: 'pan'; start: TouchLike; view: PhotoView }
    | { kind: 'pinch'; center: Point; distance: number; view: PhotoView };

const fitted: PhotoView = { x: 0, y: 0, scale: 1 };
const maximumScale = 4;

function clamp(value: number, min: number, max: number) {
    return Math.min(max, Math.max(min, value));
}

function pinchPoints(first: TouchLike, second: TouchLike, target: HTMLElement) {
    const { left, top, width, height } = target.getBoundingClientRect();

    return {
        center: {
            x: (first.clientX + second.clientX) / 2 - left - width / 2,
            y: (first.clientY + second.clientY) / 2 - top - height / 2,
        },
        distance: Math.max(
            1,
            Math.hypot(
                second.clientX - first.clientX,
                second.clientY - first.clientY,
            ),
        ),
    };
}

export function usePhotoZoom(getImage: () => HTMLImageElement | null) {
    const [view, setViewState] = useState<PhotoView>(fitted);
    const viewRef = useRef<PhotoView>(fitted);
    const gestureRef = useRef<Gesture | null>(null);

    const commitView = useCallback((next: PhotoView) => {
        viewRef.current = next;
        setViewState(next);
    }, []);

    const reset = useCallback(() => {
        commitView(fitted);
        gestureRef.current = null;
    }, [commitView]);

    const setView = useCallback(
        (next: PhotoView) => {
            const image = getImage();

            if (
                !image?.naturalWidth ||
                !image.naturalHeight ||
                next.scale <= 1.02
            ) {
                commitView(fitted);

                return;
            }

            const {
                clientWidth: width,
                clientHeight: height,
                naturalWidth,
                naturalHeight,
            } = image;
            const fit = Math.min(width / naturalWidth, height / naturalHeight);
            const maxX = Math.max(
                0,
                (naturalWidth * fit * next.scale - width) / 2,
            );
            const maxY = Math.max(
                0,
                (naturalHeight * fit * next.scale - height) / 2,
            );

            commitView({
                x: clamp(next.x, -maxX, maxX),
                y: clamp(next.y, -maxY, maxY),
                scale: next.scale,
            });
        },
        [commitView, getImage],
    );

    const zoomBy = useCallback(
        (multiplier: number) => {
            const current = viewRef.current;
            const scale = clamp(current.scale * multiplier, 1, maximumScale);
            const ratio = scale / current.scale;

            setView({ x: current.x * ratio, y: current.y * ratio, scale });
        },
        [setView],
    );

    const panBy = useCallback(
        (x: number, y: number) => {
            const current = viewRef.current;

            setView({
                scale: current.scale,
                x: current.x + x,
                y: current.y + y,
            });
        },
        [setView],
    );

    const onContactsChanged = useCallback(
        (event: TouchEvent | ReactTouchEvent<HTMLElement>) => {
            const first = event.touches.item(0);
            const second = event.touches.item(1);

            if (!first) {
                gestureRef.current = null;
            } else if (
                second &&
                event.currentTarget instanceof HTMLElement &&
                event.cancelable
            ) {
                event.preventDefault();
                gestureRef.current = {
                    kind: 'pinch',
                    ...pinchPoints(first, second, event.currentTarget),
                    view: viewRef.current,
                };
            } else if (viewRef.current.scale > 1 || gestureRef.current) {
                if (event.cancelable) {
                    event.preventDefault();
                }

                gestureRef.current = {
                    kind: 'pan',
                    start: first,
                    view: viewRef.current,
                };
            }
        },
        [],
    );

    const onTouchMove = useCallback(
        (event: TouchEvent | ReactTouchEvent<HTMLElement>) => {
            const gesture = gestureRef.current;
            const first = event.touches.item(0);

            if (!gesture || !first || !event.cancelable) {
                return;
            }

            event.preventDefault();
            const second = event.touches.item(1);

            if (
                gesture.kind === 'pinch' &&
                second &&
                event.currentTarget instanceof HTMLElement
            ) {
                const { distance, center } = pinchPoints(
                    first,
                    second,
                    event.currentTarget,
                );
                const scale = clamp(
                    (gesture.view.scale * distance) / gesture.distance,
                    1,
                    maximumScale,
                );
                const ratio = scale / gesture.view.scale;

                // Keep the same image detail under the moving pinch midpoint.
                setView({
                    scale,
                    x: center.x - (gesture.center.x - gesture.view.x) * ratio,
                    y: center.y - (gesture.center.y - gesture.view.y) * ratio,
                });
            } else if (gesture.kind === 'pan') {
                setView({
                    scale: gesture.view.scale,
                    x: gesture.view.x + first.clientX - gesture.start.clientX,
                    y: gesture.view.y + first.clientY - gesture.start.clientY,
                });
            }
        },
        [setView],
    );

    const onTouchCancel = useCallback(() => {
        gestureRef.current = null;
    }, []);

    const zoomed = view.scale > 1;
    const canZoomIn = view.scale < maximumScale;
    const transform = zoomed
        ? `translate(${view.x}px, ${view.y}px) scale(${view.scale})`
        : undefined;

    return {
        zoomed,
        canZoomIn,
        transform,
        reset,
        zoomBy,
        panBy,
        onContactsChanged,
        onTouchMove,
        onTouchCancel,
    };
}
