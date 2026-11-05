import { useEffect, useRef, useState, useCallback, type KeyboardEvent } from 'react';
import { asset } from './types';

export interface GalleryItem {
    id: string;
    filename: string;
    /** A photograph managed through the portal; bundled images use filename. */
    src?: string;
    title: string;
    category?: string;
    description?: string;
}

export const DEFAULT_GALLERY_ITEMS: GalleryItem[] = [
    {
        id: 'practical-1',
        filename: 'sudent_Pratical.jpeg',
        title: 'Practical Science Session',
        category: 'Discovery & STEM',
        description: 'Hands-on laboratory experiments fostering inquiry, analytical thinking, and scientific precision.',
    },
    {
        id: 'lab-work',
        filename: 'sudent_Pratical5.jpeg',
        title: 'Advanced Laboratory Exploration',
        category: 'Comprehensive College',
        description: 'Learners applying theoretical principles through guided chemistry and biology lab sessions.',
    },
    {
        id: 'classroom',
        filename: 'student_in_class.jpg',
        title: 'Engaged Classroom Learning',
        category: 'Primary & Secondary',
        description: 'Supportive educators facilitating collaborative discussions, reading mastery, and critical inquiry.',
    },
    {
        id: 'group-study',
        filename: 'sudent_Pratical3.jpeg',
        title: 'Collaborative Group Study',
        category: 'Teamwork & Character',
        description: 'Peer-to-peer problem solving and academic projects building mutual respect and confidence.',
    },
    {
        id: 'campus-life',
        filename: 'student_background.jpg',
        title: 'Campus Life & Community',
        category: 'Richsteve Culture',
        description: 'A disciplined, warm, and inspiring school environment in Utonkon, Ado L.G.A., Benue State.',
    },
    {
        id: 'timetable-preview',
        filename: 'timetable.jpg',
        title: 'Structured Academic Timetable',
        category: 'Academic Excellence',
        description: 'Curriculum structured for comprehensive development across arts, sciences, and technical disciplines.',
    },
    {
        id: 'proprietor-view',
        filename: 'proprietor.jpg',
        title: 'Proprietor’s Leadership',
        category: 'Administration & Vision',
        description: 'Guiding the school with dedication to moral rectitude, academic excellence, and modern infrastructure.',
    },
];

export interface CurvedGalleryProps {
    items?: GalleryItem[];
    variant?: 'stacked' | 'curved';
}

// -------------------------------------------------------------
// 1. 3D STACKED-CARD CAROUSEL (PHASE 31.31 HOMEPAGE SHOWCASE)
// -------------------------------------------------------------
export function StackedCarouselGallery({ items = DEFAULT_GALLERY_ITEMS }: { items?: GalleryItem[] }) {
    const [activeIndex, setActiveIndex] = useState(0);
    const [hoveredIndex, setHoveredIndex] = useState<number | null>(null);
    const [selectedItem, setSelectedItem] = useState<GalleryItem | null>(null);
    const [windowWidth, setWindowWidth] = useState(typeof window !== 'undefined' ? window.innerWidth : 1200);

    const touchStartX = useRef<number | null>(null);
    const containerRef = useRef<HTMLDivElement>(null);

    // Responsive screen width listener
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

    // Get 3D transform and depth styling for each card
    const getCardStyle = (offset: number, isHovered: boolean) => {
        // Enforce maximum visible cards:
        // Desktop: max 5 images (offsets -2, -1, 0, 1, 2)
        // Tablet & Mobile: max 3 images (offsets -1, 0, 1)
        const maxOffset = isDesktop ? 2 : 1;
        if (Math.abs(offset) > maxOffset) {
            return {
                transform: `translateX(${offset > 0 ? 500 : -500}px) scale(0.6) translateZ(-200px)`,
                opacity: 0,
                pointerEvents: 'none' as const,
                zIndex: 0,
                visibility: 'hidden' as const,
            };
        }

        // Active center card
        if (offset === 0) {
            const hoverRise = isHovered ? -16 : 0;
            const hoverScale = isHovered ? 1.08 : 1.04;
            return {
                transform: `translateX(0px) translateY(${hoverRise}px) scale(${hoverScale}) translateZ(50px)`,
                zIndex: isHovered ? 20 : 12,
                opacity: 1,
                filter: 'brightness(1)',
                boxShadow: isHovered
                    ? '0 30px 60px -8px rgba(0, 32, 69, 0.32), 0 12px 24px -2px rgba(0, 32, 69, 0.14)'
                    : '0 20px 45px -5px rgba(0, 32, 69, 0.22), 0 8px 16px -2px rgba(0, 32, 69, 0.08)',
            };
        }

        // Immediate adjacent cards (offsets -1 and +1)
        if (Math.abs(offset) === 1) {
            const dir = offset > 0 ? 1 : -1;
            const xDist = isDesktop ? 240 : (isTablet ? 180 : 120);
            const hoverRise = isHovered ? -14 : 0;
            const baseScale = isDesktop ? 0.88 : (isTablet ? 0.84 : 0.78);
            const scale = isHovered ? baseScale * 1.05 : baseScale;
            const rotY = isDesktop ? -dir * 12 : -dir * 8;
            const baseOpacity = isMobile ? 0.55 : 0.85;

            return {
                transform: `translateX(${dir * xDist}px) translateY(${hoverRise}px) scale(${scale}) rotateY(${rotY}deg) translateZ(-40px)`,
                zIndex: isHovered ? 15 : 6,
                opacity: isHovered ? 1 : baseOpacity,
                filter: isHovered ? 'brightness(1)' : 'brightness(0.92)',
                boxShadow: isHovered
                    ? '0 24px 50px -6px rgba(0, 32, 69, 0.26)'
                    : '0 12px 25px -4px rgba(0, 32, 69, 0.15)',
            };
        }

        // Outer cards on desktop (offsets -2 and +2)
        if (Math.abs(offset) === 2 && isDesktop) {
            const dir = offset > 0 ? 1 : -1;
            const xDist = 410;
            const hoverRise = isHovered ? -12 : 0;
            const baseScale = 0.72;
            const scale = isHovered ? baseScale * 1.05 : baseScale;
            const rotY = -dir * 18;

            return {
                transform: `translateX(${dir * xDist}px) translateY(${hoverRise}px) scale(${scale}) rotateY(${rotY}deg) translateZ(-100px)`,
                zIndex: isHovered ? 14 : 2,
                opacity: isHovered ? 0.85 : 0.6,
                filter: isHovered ? 'brightness(0.95)' : 'brightness(0.82)',
                boxShadow: isHovered
                    ? '0 18px 40px -4px rgba(0, 32, 69, 0.2)'
                    : '0 8px 18px -2px rgba(0, 32, 69, 0.1)',
            };
        }

        return {
            opacity: 0,
            pointerEvents: 'none' as const,
            zIndex: 0,
        };
    };

    return (
        <section
            ref={containerRef}
            className="stacked-carousel-container"
            aria-label="Interactive school photo carousel"
            onKeyDown={handleKeyDown}
            tabIndex={0}
            onTouchStart={handleTouchStart}
            onTouchEnd={handleTouchEnd}
        >
            <div className="stacked-carousel-controls">
                <span className="stacked-carousel-hint">
                    <span className="hint-icon" aria-hidden="true">✦</span> Click any side photo or use arrows to navigate
                </span>
                <div className="gallery-nav-buttons" role="group" aria-label="Carousel navigation">
                    <button
                        type="button"
                        className="gallery-nav-btn prev"
                        onClick={handlePrev}
                        aria-label="Previous photograph"
                    >
                        ←
                    </button>
                    <button
                        type="button"
                        className="gallery-nav-btn next"
                        onClick={handleNext}
                        aria-label="Next photograph"
                    >
                        →
                    </button>
                </div>
            </div>

            <div className="stacked-carousel-stage" role="region" aria-label="3D stacked photo showcase">
                {items.map((item, idx) => {
                    const offset = getOffset(idx);
                    const isHovered = hoveredIndex === idx;
                    const style = getCardStyle(offset, isHovered);
                    const isActive = offset === 0;

                    return (
                        <figure
                            key={item.id}
                            className={`stacked-card ${isActive ? 'is-active' : ''} ${isHovered ? 'is-hovered' : ''}`}
                            style={style}
                            onMouseEnter={() => setHoveredIndex(idx)}
                            onMouseLeave={() => setHoveredIndex(null)}
                            onClick={() => {
                                if (isActive) {
                                    setSelectedItem(item);
                                } else {
                                    setActiveIndex(idx);
                                }
                            }}
                            role="button"
                            tabIndex={0}
                            aria-label={`${item.title} (${item.category || 'School Life'}) - ${isActive ? 'Active photograph. Click to enlarge.' : 'Click to bring to center.'}`}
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
                            <div className="card-image-wrap">
                                <img
                                    src={asset(item.filename)}
                                    alt={item.title}
                                    loading="lazy"
                                    draggable={false}
                                    className="curved-gallery-img"
                                    onError={(e) => {
                                        (e.currentTarget as HTMLElement).style.display = 'none';
                                    }}
                                />
                                {isActive && (
                                    <div className="card-overlay" aria-hidden="true">
                                        <span className="zoom-indicator">⊕ View Photo</span>
                                    </div>
                                )}
                            </div>
                            <figcaption className="curved-gallery-caption">
                                {item.category && <span className="card-category">{item.category}</span>}
                                <h3 className="card-title">{item.title}</h3>
                            </figcaption>
                        </figure>
                    );
                })}
            </div>

            {/* Dot Indicators */}
            <div className="stacked-carousel-dots" role="tablist" aria-label="Photo carousel slides">
                {items.map((item, idx) => (
                    <button
                        key={item.id}
                        type="button"
                        role="tab"
                        aria-selected={idx === activeIndex}
                        className={`stacked-carousel-dot ${idx === activeIndex ? 'is-active' : ''}`}
                        onClick={() => setActiveIndex(idx)}
                        aria-label={`Slide ${idx + 1}: ${item.title}`}
                    />
                ))}
            </div>

            {/* Lightbox Modal on Card Click */}
            {selectedItem && (
                <div
                    className="gallery-modal-backdrop"
                    role="dialog"
                    aria-modal="true"
                    aria-labelledby="stacked-gallery-modal-title"
                    onClick={() => setSelectedItem(null)}
                >
                    <div
                        className="gallery-modal-content"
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
                            src={asset(selectedItem.filename)}
                            alt={selectedItem.title}
                            className="gallery-modal-img"
                        />
                        <div className="gallery-modal-info">
                            <span className="badge">{selectedItem.category}</span>
                            <h2 id="stacked-gallery-modal-title">{selectedItem.title}</h2>
                            {selectedItem.description && <p>{selectedItem.description}</p>}
                        </div>
                    </div>
                </div>
            )}
        </section>
    );
}

// -------------------------------------------------------------
// 2. CURVED TRACK GALLERY (PRESERVED FOR DEDICATED /gallery PAGE)
// -------------------------------------------------------------
export function CurvedTrackGallery({ items = DEFAULT_GALLERY_ITEMS }: { items?: GalleryItem[] }) {
    const trackRef = useRef<HTMLDivElement>(null);
    const containerRef = useRef<HTMLDivElement>(null);

    const [isDragging, setIsDragging] = useState(false);
    const [startX, setStartX] = useState(0);
    const [scrollLeftState, setScrollLeftState] = useState(0);
    const [selectedItem, setSelectedItem] = useState<GalleryItem | null>(null);
    const [hoveredIndex, setHoveredIndex] = useState<number | null>(null);
    const [scrollX, setScrollX] = useState(0);

    const updateScrollMetrics = useCallback(() => {
        if (trackRef.current) {
            setScrollX(trackRef.current.scrollLeft);
        }
    }, []);

    useEffect(() => {
        const track = trackRef.current;
        if (!track) return;

        track.addEventListener('scroll', updateScrollMetrics, { passive: true });
        updateScrollMetrics();

        return () => track.removeEventListener('scroll', updateScrollMetrics);
    }, [updateScrollMetrics]);

    // Drag-to-scroll interaction
    const handleMouseDown = (e: React.MouseEvent) => {
        if (!trackRef.current) return;
        setIsDragging(true);
        setStartX(e.pageX - trackRef.current.offsetLeft);
        setScrollLeftState(trackRef.current.scrollLeft);
    };

    const handleMouseLeaveOrUp = () => {
        setIsDragging(false);
    };

    const handleMouseMove = (e: React.MouseEvent) => {
        if (!isDragging || !trackRef.current) return;
        e.preventDefault();
        const x = e.pageX - trackRef.current.offsetLeft;
        const walk = (x - startX) * 1.6;
        trackRef.current.scrollLeft = scrollLeftState - walk;
    };

    // Wheel interaction (smooth horizontal scroll)
    const handleWheel = (e: React.WheelEvent) => {
        if (!trackRef.current) return;
        if (Math.abs(e.deltaX) > Math.abs(e.deltaY)) {
            return;
        }
        if (Math.abs(e.deltaY) > 5) {
            e.preventDefault();
            trackRef.current.scrollBy({
                left: e.deltaY * 1.8,
                behavior: 'smooth',
            });
        }
    };

    // Scroll arrow helpers
    const scrollByAmount = (amount: number) => {
        if (trackRef.current) {
            trackRef.current.scrollBy({ left: amount, behavior: 'smooth' });
        }
    };

    // Keyboard navigation
    const handleKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
        if (e.key === 'ArrowRight') {
            e.preventDefault();
            scrollByAmount(300);
        } else if (e.key === 'ArrowLeft') {
            e.preventDefault();
            scrollByAmount(-300);
        }
    };

    // Calculate arc transform for each card based on its position relative to viewport center
    const getCardTransform = (index: number) => {
        if (!trackRef.current) return {};
        const containerWidth = trackRef.current.clientWidth || 1000;
        const cardWidth = 280;
        const cardGap = 24;
        const paddingLeft = 48;

        const cardCenter = paddingLeft + index * (cardWidth + cardGap) + cardWidth / 2;
        const visibleCenter = scrollX + containerWidth / 2;
        const distFromCenter = cardCenter - visibleCenter;

        const normDist = Math.max(-1.5, Math.min(1.5, distFromCenter / (containerWidth / 2)));
        const translateY = Math.pow(normDist, 2) * 24;
        const rotateZ = normDist * 4.2;

        const isHovered = hoveredIndex === index;

        return {
            transform: isHovered
                ? `translateY(${translateY - 14}px) rotateZ(0deg) scale(1.10)`
                : `translateY(${translateY}px) rotateZ(${rotateZ}deg) scale(1)`,
            zIndex: isHovered ? 12 : Math.max(1, Math.round(10 - Math.abs(normDist) * 3)),
            transition: isDragging
                ? 'none'
                : 'transform 0.4s cubic-bezier(0.22, 1, 0.36, 1), box-shadow 0.4s ease, z-index 0.2s ease',
        };
    };

    return (
        <section
            ref={containerRef}
            className="curved-gallery-section"
            aria-label="Interactive school photo gallery"
            onKeyDown={handleKeyDown}
            tabIndex={0}
        >
            <div className="curved-gallery-controls">
                <span className="gallery-hint">
                    <span className="drag-icon" aria-hidden="true">⇄</span> Drag or scroll horizontally to explore the curve
                </span>
                <div className="gallery-nav-buttons" role="group" aria-label="Gallery controls">
                    <button
                        type="button"
                        className="gallery-nav-btn prev"
                        onClick={() => scrollByAmount(-320)}
                        aria-label="Scroll gallery left"
                    >
                        ←
                    </button>
                    <button
                        type="button"
                        className="gallery-nav-btn next"
                        onClick={() => scrollByAmount(320)}
                        aria-label="Scroll gallery right"
                    >
                        →
                    </button>
                </div>
            </div>

            <div
                ref={trackRef}
                className={`curved-gallery-track ${isDragging ? 'is-dragging' : ''}`}
                onMouseDown={handleMouseDown}
                onMouseLeave={handleMouseLeaveOrUp}
                onMouseUp={handleMouseLeaveOrUp}
                onMouseMove={handleMouseMove}
                onWheel={handleWheel}
                role="region"
                aria-label="Scrollable curved gallery"
            >
                <div className="curved-gallery-rail">
                    {items.map((item, idx) => {
                        const style = getCardTransform(idx);
                        return (
                            <figure
                                key={item.id}
                                className={`curved-gallery-card ${hoveredIndex === idx ? 'is-hovered' : ''}`}
                                style={style}
                                onMouseEnter={() => setHoveredIndex(idx)}
                                onMouseLeave={() => setHoveredIndex(null)}
                                onClick={() => {
                                    if (!isDragging) setSelectedItem(item);
                                }}
                                role="button"
                                tabIndex={0}
                                aria-label={`View photo: ${item.title}`}
                                onKeyDown={(e) => {
                                    if (e.key === 'Enter' || e.key === ' ') {
                                        e.preventDefault();
                                        setSelectedItem(item);
                                    }
                                }}
                            >
                                <div className="card-image-wrap">
                                    <img
                                        src={asset(item.filename)}
                                        alt={item.title}
                                        loading="lazy"
                                        draggable={false}
                                        className="curved-gallery-img"
                                        onError={(e) => {
                                            (e.currentTarget as HTMLElement).style.display = 'none';
                                        }}
                                    />
                                    <div className="card-overlay" aria-hidden="true">
                                        <span className="zoom-indicator">⊕ Zoom</span>
                                    </div>
                                </div>
                                <figcaption className="curved-gallery-caption">
                                    {item.category && <span className="card-category">{item.category}</span>}
                                    <h3 className="card-title">{item.title}</h3>
                                </figcaption>
                            </figure>
                        );
                    })}
                </div>
            </div>

            {/* Lightbox Modal */}
            {selectedItem && (
                <div
                    className="gallery-modal-backdrop"
                    role="dialog"
                    aria-modal="true"
                    aria-labelledby="gallery-modal-title"
                    onClick={() => setSelectedItem(null)}
                >
                    <div
                        className="gallery-modal-content"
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
                            src={asset(selectedItem.filename)}
                            alt={selectedItem.title}
                            className="gallery-modal-img"
                        />
                        <div className="gallery-modal-info">
                            <span className="badge">{selectedItem.category}</span>
                            <h2 id="gallery-modal-title">{selectedItem.title}</h2>
                            {selectedItem.description && <p>{selectedItem.description}</p>}
                        </div>
                    </div>
                </div>
            )}
        </section>
    );
}

// -------------------------------------------------------------
// 3. MAIN EXPORT: CurvedGallery
// Defaults to 'stacked' for Homepage showcase, supports 'curved'
// for the dedicated /gallery page.
// -------------------------------------------------------------
export function CurvedGallery({ items = DEFAULT_GALLERY_ITEMS, variant = 'stacked' }: CurvedGalleryProps) {
    if (variant === 'curved') {
        return <CurvedTrackGallery items={items} />;
    }
    return <StackedCarouselGallery items={items} />;
}
