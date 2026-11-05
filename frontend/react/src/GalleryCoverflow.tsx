import { useState, useEffect, useRef, useCallback, type KeyboardEvent } from 'react';
import { asset } from './types';
import { DEFAULT_GALLERY_ITEMS, type GalleryItem } from './CurvedGallery';

interface ManagedGalleryItem {
    id: number;
    title: string;
    category: string;
    description: string;
    photo_url: string;
}

const itemImage = (item: GalleryItem) => item.src || asset(item.filename);

export function GalleryCoverflow({ items: givenItems }: { items?: GalleryItem[] }) {
    // Photographs the school has added replace the bundled set. A failed or empty
    // answer leaves the bundled set showing, so the page is never blank.
    const [managedItems, setManagedItems] = useState<GalleryItem[]>([]);
    useEffect(() => {
        if (givenItems)
            return;
        const ctrl = new AbortController();
        fetch('/api/gallery', { signal: ctrl.signal, credentials: 'same-origin' })
            .then(res => (res.ok ? res.json() : []))
            .then((list: ManagedGalleryItem[]) => {
                setManagedItems(list.map(i => ({ id: `managed-${i.id}`, filename: '', src: i.photo_url, title: i.title, category: i.category, description: i.description })));
            })
            .catch(() => undefined);
        return () => ctrl.abort();
    }, [givenItems]);
    const items = givenItems ?? (managedItems.length > 0 ? managedItems : DEFAULT_GALLERY_ITEMS);
    const [activeIndex, setActiveIndex] = useState(0);
    const [hoveredIndex, setHoveredIndex] = useState<number | null>(null);
    const [selectedItem, setSelectedItem] = useState<GalleryItem | null>(null);
    const [windowWidth, setWindowWidth] = useState(typeof window !== 'undefined' ? window.innerWidth : 1200);

    const touchStartX = useRef<number | null>(null);
    const containerRef = useRef<HTMLDivElement>(null);

    // Responsive screen width tracking
    useEffect(() => {
        const handleResize = () => setWindowWidth(window.innerWidth);
        window.addEventListener('resize', handleResize);
        return () => window.removeEventListener('resize', handleResize);
    }, []);

    const total = items.length;
    const isDesktop = windowWidth > 900;
    const isTablet = windowWidth <= 900 && windowWidth > 600;
    const isMobile = windowWidth <= 600;

    const handlePrev = useCallback(() => {
        setActiveIndex((prev) => (prev - 1 + total) % total);
    }, [total]);

    const handleNext = useCallback(() => {
        setActiveIndex((prev) => (prev + 1) % total);
    }, [total]);

    // Keyboard navigation
    const handleKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
        if (e.key === 'ArrowLeft') {
            e.preventDefault();
            handlePrev();
        } else if (e.key === 'ArrowRight') {
            e.preventDefault();
            handleNext();
        }
    };

    // Touch swipe navigation
    const handleTouchStart = (e: React.TouchEvent) => {
        touchStartX.current = e.touches[0].clientX;
    };

    const handleTouchEnd = (e: React.TouchEvent) => {
        if (touchStartX.current === null) return;
        const diff = e.changedTouches[0].clientX - touchStartX.current;
        if (Math.abs(diff) > 40) {
            if (diff > 0) {
                handlePrev();
            } else {
                handleNext();
            }
        }
        touchStartX.current = null;
    };

    // Calculate signed circular offset in [-floor(N/2), floor(N/2)]
    const getOffset = (index: number) => {
        let diff = index - activeIndex;
        while (diff > total / 2) diff -= total;
        while (diff < -total / 2) diff += total;
        return diff;
    };

    // Positioner styles (handles Coverflow 3D space)
    const getPositionerStyle = (offset: number) => {
        // Enforce visible rules:
        // Desktop: max 5 visible cards (offsets -2 to +2)
        // Tablet & Mobile: max 3 visible cards (offsets -1 to +1)
        const maxOffset = isDesktop ? 2 : 1;
        if (Math.abs(offset) > maxOffset) {
            return {
                transform: `translateX(${offset > 0 ? 600 : -600}px) scale(0.5) translateZ(-300px)`,
                opacity: 0,
                pointerEvents: 'none' as const,
                zIndex: 0,
                visibility: 'hidden' as const,
            };
        }

        // Center active card
        if (offset === 0) {
            return {
                transform: 'translateX(0px) translateY(0px) scale(1) translateZ(80px) rotateY(0deg)',
                zIndex: 10,
                opacity: 1,
                filter: 'brightness(1)',
            };
        }

        // Immediate side cards (-1 and +1)
        if (Math.abs(offset) === 1) {
            const dir = offset > 0 ? 1 : -1;
            const xDist = isDesktop ? 290 : (isTablet ? 200 : 130);
            const scale = isDesktop ? 0.82 : (isTablet ? 0.78 : 0.74);
            const rotY = dir * -25;
            const opacity = isMobile ? 0.6 : 0.88;

            return {
                transform: `translateX(${dir * xDist}px) scale(${scale}) rotateY(${rotY}deg) translateZ(-60px)`,
                zIndex: 6,
                opacity,
                filter: 'brightness(0.9)',
            };
        }

        // Outer side cards on desktop (-2 and +2)
        if (Math.abs(offset) === 2 && isDesktop) {
            const dir = offset > 0 ? 1 : -1;
            const xDist = 510;
            const scale = 0.65;
            const rotY = dir * -35;

            return {
                transform: `translateX(${dir * xDist}px) scale(${scale}) rotateY(${rotY}deg) translateZ(-160px)`,
                zIndex: 2,
                opacity: 0.65,
                filter: 'brightness(0.8)',
            };
        }

        return {
            opacity: 0,
            pointerEvents: 'none' as const,
            zIndex: 0,
            visibility: 'hidden' as const,
        };
    };

    return (
        <section
            ref={containerRef}
            className="coverflow-cinema-container"
            aria-label="Richsteve Academy 3D Coverflow Gallery"
            onKeyDown={handleKeyDown}
            tabIndex={0}
            onTouchStart={handleTouchStart}
            onTouchEnd={handleTouchEnd}
        >
            {/* Header presentation */}
            <div className="coverflow-cinema-header">
                <div className="coverflow-eyebrow-wrap">
                    <span className="coverflow-eyebrow-line" aria-hidden="true" />
                    <span className="coverflow-eyebrow-text">OUR SCHOOL</span>
                    <span className="coverflow-eyebrow-line" aria-hidden="true" />
                </div>
                <h1 className="coverflow-cinema-title">Life at Richsteve Academy</h1>
                <p className="coverflow-cinema-subtitle">
                    A glimpse into our learning, activities, and school community.
                </p>
            </div>

            {/* 3D Perspective Stage */}
            <div className="coverflow-stage" role="region" aria-label="Cinematic 3D photograph gallery">
                {items.map((item, idx) => {
                    const offset = getOffset(idx);
                    const isHovered = hoveredIndex === idx;
                    const isActive = offset === 0;
                    const positionerStyle = getPositionerStyle(offset);

                    return (
                        <div
                            key={item.id}
                            className={`coverflow-card-positioner ${isActive ? 'is-active-card' : ''}`}
                            style={positionerStyle}
                            onClick={() => {
                                if (isActive) {
                                    setSelectedItem(item);
                                } else {
                                    setActiveIndex(idx);
                                }
                            }}
                            role="button"
                            tabIndex={0}
                            aria-label={`${item.title} (${item.category || 'School Life'}) - ${isActive ? 'Active. Click to enlarge.' : 'Click to bring to center.'}`}
                            onKeyDown={(e) => {
                                if (e.key === 'Enter' || e.key === ' ') {
                                    e.preventDefault();
                                    if (isActive) {
                                        setSelectedItem(item);
                                    } else {
                                        setActiveIndex(idx);
                                    }
                                }
                            }}
                        >
                            {/* Nested Transform Wrapper for Hover-to-Rise Composition */}
                            <div
                                className={`coverflow-card-hover-wrapper ${isHovered ? 'is-hovered' : ''}`}
                                onMouseEnter={() => setHoveredIndex(idx)}
                                onMouseLeave={() => setHoveredIndex(null)}
                            >
                                <figure className="coverflow-card">
                                    <div className="coverflow-img-box">
                                        <img
                                            src={itemImage(item)}
                                            alt={item.title}
                                            className="coverflow-img"
                                            loading="lazy"
                                            draggable={false}
                                            onError={(e) => {
                                                (e.currentTarget as HTMLElement).style.display = 'none';
                                            }}
                                        />
                                        <div className="coverflow-overlay" />
                                        {isActive && (
                                            <div className="coverflow-active-badge">
                                                <span>⊕ View Photo</span>
                                            </div>
                                        )}
                                    </div>
                                    <figcaption className="coverflow-caption">
                                        {item.category && (
                                            <span className="coverflow-category">{item.category}</span>
                                        )}
                                        <h3 className="coverflow-title">{item.title}</h3>
                                    </figcaption>
                                </figure>
                            </div>
                        </div>
                    );
                })}
            </div>

            {/* Glossy Reflection Floor Surface */}
            <div className="coverflow-reflection-floor" aria-hidden="true" />

            {/* Navigation Bar: Previous, Dots, Next */}
            <div className="coverflow-nav-controls" role="group" aria-label="Gallery navigation controls">
                <button
                    type="button"
                    className="coverflow-arrow-btn prev"
                    onClick={handlePrev}
                    aria-label="Previous photograph"
                >
                    ←
                </button>

                <div className="coverflow-dots" role="tablist" aria-label="Photograph slides">
                    {items.map((item, idx) => (
                        <button
                            key={item.id}
                            type="button"
                            role="tab"
                            aria-selected={idx === activeIndex}
                            className={`coverflow-dot ${idx === activeIndex ? 'is-active' : ''}`}
                            onClick={() => setActiveIndex(idx)}
                            aria-label={`Slide ${idx + 1}: ${item.title}`}
                        />
                    ))}
                </div>

                <button
                    type="button"
                    className="coverflow-arrow-btn next"
                    onClick={handleNext}
                    aria-label="Next photograph"
                >
                    →
                </button>
            </div>

            {/* Accessible Lightbox Modal */}
            {selectedItem && (
                <div
                    className="gallery-modal-backdrop"
                    role="dialog"
                    aria-modal="true"
                    aria-labelledby="coverflow-modal-title"
                    onClick={() => setSelectedItem(null)}
                >
                    <div
                        className="gallery-modal-content coverflow-modal-content"
                        onClick={(e) => e.stopPropagation()}
                    >
                        <button
                            type="button"
                            className="gallery-modal-close"
                            onClick={() => setSelectedItem(null)}
                            aria-label="Close enlarged view"
                        >
                            ✕
                        </button>
                        <img
                            src={itemImage(selectedItem)}
                            alt={selectedItem.title}
                            className="gallery-modal-img"
                        />
                        <div className="gallery-modal-info">
                            <span className="badge">{selectedItem.category}</span>
                            <h2 id="coverflow-modal-title">{selectedItem.title}</h2>
                            {selectedItem.description && <p>{selectedItem.description}</p>}
                        </div>
                    </div>
                </div>
            )}
        </section>
    );
}

