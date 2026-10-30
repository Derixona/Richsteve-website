import { useEffect, useRef, useState, useCallback, type KeyboardEvent } from 'react';
import { asset } from './types';

export interface GalleryItem {
    id: string;
    filename: string;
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

export function CurvedGallery({ items = DEFAULT_GALLERY_ITEMS }: { items?: GalleryItem[] }) {
    const trackRef = useRef<HTMLDivElement>(null);
    const containerRef = useRef<HTMLDivElement>(null);

    const [isDragging, setIsDragging] = useState(false);
    const [startX, setStartX] = useState(0);
    const [scrollLeftState, setScrollLeftState] = useState(0);
    const [selectedItem, setSelectedItem] = useState<GalleryItem | null>(null);
    const [hoveredIndex, setHoveredIndex] = useState<number | null>(null);

    // Track scroll position to update arc transforms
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
        const walk = (x - startX) * 1.6; // Scroll speed multiplier
        trackRef.current.scrollLeft = scrollLeftState - walk;
    };

    // Wheel interaction (smooth horizontal scroll)
    const handleWheel = (e: React.WheelEvent) => {
        if (!trackRef.current) return;
        if (Math.abs(e.deltaX) > Math.abs(e.deltaY)) {
            // Native horizontal swipe, let it pass
            return;
        }
        // Vertical wheel translates to horizontal track scroll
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

        // Normalized distance (-1 at left edge, 0 at center, +1 at right edge)
        const normDist = Math.max(-1.5, Math.min(1.5, distFromCenter / (containerWidth / 2)));

        // Shallow upward arch: center cards rise slightly, edges dip down
        // parabola: translateY = normDist^2 * 28px
        const translateY = Math.pow(normDist, 2) * 24;
        // Subtle rotational tilt along the curve: -4.5deg on left, +4.5deg on right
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

            {/* Accessible Lightbox Modal on Card Click */}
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
