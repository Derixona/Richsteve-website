import React, { useEffect, useState, useCallback, useRef } from 'react';
import { asset } from './types';

export interface SlideshowImage {
    src: string;
    alt: string;
    theme?: string;
    caption?: string;
}

export const HOMEPAGE_HERO_SLIDES: SlideshowImage[] = [
    {
        src: asset('student_in_class.jpg'),
        alt: 'Classroom learning with engaged students and supportive teaching at Richsteve Academy',
        theme: 'Classroom Learning',
        caption: 'Engaged Classroom Learning · Primary & Comprehensive College',
    },
    {
        src: asset('sudent_Pratical3.jpeg'),
        alt: 'Students participating collaboratively in academic school activities and group study',
        theme: 'School Activities',
        caption: 'Collaborative Learning & Student Activities',
    },
    {
        src: asset('sudent_Pratical.jpeg'),
        alt: 'Students conducting science practicals and laboratory experiments in the RCCU lab',
        theme: 'Practical & Laboratory Learning',
        caption: 'Hands-on Science & Vocational Laboratory Sessions',
    },
    {
        src: asset('student_background.jpg'),
        alt: 'Richsteve Academy students gathered on campus grounds during community assembly in Utonkon',
        theme: 'Campus Life',
        caption: 'Vibrant Campus Life · Utonkon, Benue State',
    },
    {
        src: asset('curriculum.jpg'),
        alt: 'Comprehensive educational curriculum, books, and learning resources at Richsteve Academy',
        theme: 'Books & Academic Achievement',
        caption: 'Comprehensive Curriculum & Academic Excellence',
    },
];

export const LOGIN_INTRO_SLIDES: SlideshowImage[] = [
    {
        src: asset('curriculum.jpg'),
        alt: 'Open books, academic curriculum, and learning materials fostering literacy and curiosity',
        theme: 'Open Books & Learning Materials',
        caption: 'Knowledge & Literacy Foundations',
    },
    {
        src: asset('sudent_Pratical5.jpeg'),
        alt: 'Students working with notebooks, pens, and pencils in focused academic study',
        theme: 'Pens, Pencils & Notebooks',
        caption: 'Focused Study & Analytical Skills',
    },
    {
        src: asset('sudent_Pratical.jpeg'),
        alt: 'Students interacting with science apparatus, learning blocks, and practical equipment',
        theme: 'Educational Learning Tools',
        caption: 'Hands-on Discovery & Skill Building',
    },
    {
        src: asset('student_in_class.jpg'),
        alt: 'Supportive classroom and disciplined study environment at Richsteve Academy',
        theme: 'Classroom & Study Environment',
        caption: 'Supportive & Disciplined Environment',
    },
    {
        src: asset('student_background.jpg'),
        alt: 'Students celebrating academic achievement and community milestones in Utonkon',
        theme: 'Academic Achievement & Community',
        caption: 'Celebrating Growth & Extraordinary Futures',
    },
];

export interface ImageSlideshowProps {
    images: SlideshowImage[];
    interval?: number; // default 5000ms
    transitionDuration?: number; // default 1000ms
    className?: string;
    containerClassName?: string;
    enableZoom?: boolean; // legacy prop, zoom disabled per Phase 19 update
    showIndicators?: boolean;
    showCaptions?: boolean; // Phase 22: default false (clean images with no text overlays)
    aspectRatio?: string;
    ariaLabel?: string;
}

export function ImageSlideshow({
    images,
    interval = 5000,
    transitionDuration = 1000,
    className = '',
    containerClassName = '',
    enableZoom = false,
    showIndicators = true,
    showCaptions = false,
    aspectRatio,
    ariaLabel = 'Image slideshow',
}: ImageSlideshowProps) {
    const [currentIndex, setCurrentIndex] = useState(0);
    const [isPaused, setIsPaused] = useState(false);
    const [reducedMotion, setReducedMotion] = useState(false);
    const timerRef = useRef<number | null>(null);

    // Detect prefers-reduced-motion
    useEffect(() => {
        if (typeof window === 'undefined') return;
        const mediaQuery = window.matchMedia('(prefers-reduced-motion: reduce)');
        setReducedMotion(mediaQuery.matches);

        const listener = (e: MediaQueryListEvent) => setReducedMotion(e.matches);
        if (mediaQuery.addEventListener) {
            mediaQuery.addEventListener('change', listener);
            return () => mediaQuery.removeEventListener('change', listener);
        } else if (mediaQuery.addListener) {
            mediaQuery.addListener(listener);
            return () => mediaQuery.removeListener(listener);
        }
    }, []);

    // Preload all slideshow images to prevent flashes or loading delays
    useEffect(() => {
        if (typeof window === 'undefined') return;
        images.forEach(img => {
            const el = new Image();
            el.src = img.src;
        });
    }, [images]);

    // Handle tab visibility change (pause when tab hidden, resume when visible)
    useEffect(() => {
        if (typeof document === 'undefined') return;
        const handleVisibilityChange = () => {
            setIsPaused(document.hidden);
        };

        document.addEventListener('visibilitychange', handleVisibilityChange);
        return () => document.removeEventListener('visibilitychange', handleVisibilityChange);
    }, []);

    // Automatic rotation timer
    const nextSlide = useCallback(() => {
        if (images.length <= 1) return;
        setCurrentIndex(prev => (prev + 1) % images.length);
    }, [images.length]);

    useEffect(() => {
        if (isPaused || images.length <= 1) {
            if (timerRef.current) {
                window.clearInterval(timerRef.current);
                timerRef.current = null;
            }
            return;
        }

        timerRef.current = window.setInterval(nextSlide, interval);
        return () => {
            if (timerRef.current) {
                window.clearInterval(timerRef.current);
                timerRef.current = null;
            }
        };
    }, [isPaused, images.length, interval, nextSlide]);

    const goToSlide = (index: number) => {
        setCurrentIndex(index);
    };

    if (!images || images.length === 0) {
        return null;
    }

    const durationSec = (transitionDuration / 1000).toFixed(2);
    const intervalSec = (interval / 1000).toFixed(2);

    return (
        <div
            className={`rccu-slideshow-container ${containerClassName}`}
            style={{ aspectRatio: aspectRatio || undefined }}
            role="region"
            aria-roledescription="carousel"
            aria-label={ariaLabel}
            onMouseEnter={() => setIsPaused(true)}
            onMouseLeave={() => !document.hidden && setIsPaused(false)}
            onFocus={() => setIsPaused(true)}
            onBlur={() => !document.hidden && setIsPaused(false)}
        >
            <div className={`rccu-slideshow-track ${className}`}>
                {images.map((img, index) => {
                    const isActive = index === currentIndex;
                    // Phase 19 Update: Pure opacity crossfade ONLY. No scaling, zooming, sliding, or translation.
                    const transitionStyle: React.CSSProperties = reducedMotion
                        ? {
                              opacity: isActive ? 1 : 0,
                              transition: 'opacity 0.25s ease',
                              transform: 'none',
                              pointerEvents: isActive ? 'auto' : 'none',
                              zIndex: isActive ? 2 : 1,
                          }
                        : {
                              opacity: isActive ? 1 : 0,
                              transform: 'none',
                              transition: `opacity ${durationSec}s ease-in-out`,
                              pointerEvents: isActive ? 'auto' : 'none',
                              zIndex: isActive ? 2 : 1,
                          };

                    return (
                        <div
                            key={`${img.src}-${index}`}
                            className={`rccu-slideshow-slide ${isActive ? 'is-active' : ''}`}
                            style={transitionStyle}
                            aria-hidden={!isActive}
                            aria-label={`Slide ${index + 1} of ${images.length}: ${img.theme || img.alt}`}
                        >
                            <img
                                src={img.src}
                                alt={img.alt}
                                className="rccu-slideshow-img"
                                loading={index === 0 ? 'eager' : 'lazy'}
                                style={{ transform: 'none' }}
                            />
                            {showCaptions && img.caption && (
                                <div className="rccu-slideshow-caption" aria-hidden="true">
                                    <span>{img.caption}</span>
                                </div>
                            )}
                        </div>
                    );
                })}
            </div>

            {/* Subtle indicators at bottom center */}
            {showIndicators && images.length > 1 && (
                <div
                    className="rccu-slideshow-indicators"
                    role="tablist"
                    aria-label="Slideshow slide selectors"
                >
                    {images.map((img, index) => {
                        const isActive = index === currentIndex;
                        return (
                            <button
                                key={`dot-${index}`}
                                type="button"
                                role="tab"
                                aria-selected={isActive}
                                aria-label={`Go to slide ${index + 1}: ${img.theme || img.alt}`}
                                className={`rccu-slideshow-dot ${isActive ? 'is-active' : ''}`}
                                onClick={() => goToSlide(index)}
                            />
                        );
                    })}
                </div>
            )}
        </div>
    );
}
