import { useEffect, useRef, useState } from 'react';

export interface ScrollRevealOptions {
    threshold?: number;
    rootMargin?: string;
    once?: boolean;
}

export function useScrollReveal<T extends HTMLElement = HTMLDivElement>(options: ScrollRevealOptions = {}) {
    const { threshold = 0.1, rootMargin = '0px 0px -40px 0px', once = true } = options;
    const ref = useRef<T>(null);
    const [revealed, setRevealed] = useState(false);

    useEffect(() => {
        // Fallback for environments without IntersectionObserver (or reduced motion)
        if (typeof window === 'undefined' || !('IntersectionObserver' in window)) {
            setRevealed(true);
            return;
        }

        const prefersReduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
        if (prefersReduced) {
            setRevealed(true);
            return;
        }

        const el = ref.current;
        if (!el) return;

        const observer = new IntersectionObserver(([entry]) => {
            if (entry.isIntersecting) {
                setRevealed(true);
                if (once) {
                    observer.unobserve(el);
                }
            } else if (!once) {
                setRevealed(false);
            }
        }, { threshold, rootMargin });

        observer.observe(el);
        return () => observer.disconnect();
    }, [threshold, rootMargin, once]);

    return { ref, revealed };
}
