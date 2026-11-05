import { useState, useEffect, type SyntheticEvent } from 'react';
import { asset } from './types';

export interface RoyaltyData {
    academic_session: string;
    mr_name: string;
    mr_photo: string;
    miss_name: string;
    miss_photo: string;
    joint_photo: string;
    is_published: boolean;
    coronation_date?: string;
    description?: string;
    consent_confirmed?: boolean;
}

// Neutral artwork. While nothing is published this page must not label a real
// student's photograph as a winner (audit RSA-014).
const PLACEHOLDER_ART = 'royalty-placeholder.svg';

const DEFAULT_ROYALTY: RoyaltyData = {
    academic_session: '',
    mr_name: '',
    mr_photo: '',
    miss_name: '',
    miss_photo: '',
    joint_photo: '',
    is_published: false,
    description: 'Celebrating leadership, poise, and academic excellence in our senior scholars.',
};

/** Where a stored photograph value is shown from: uploaded, bundled, or placeholder. */
export function royaltyPhotoURL(value: string): string {
    if (!value)
        return asset(PLACEHOLDER_ART);
    if (value.startsWith('/static/uploads/royalty/'))
        return `/api/royalty/photo/${value.split('/').pop()}`;
    return asset(value);
}

const showPlaceholderInstead = (e: SyntheticEvent<HTMLImageElement>) => {
    const placeholder = asset(PLACEHOLDER_ART);
    if (!e.currentTarget.src.endsWith(placeholder))
        e.currentTarget.src = placeholder;
};

export function RoyaltyShowcase() {
    const [royalty, setRoyalty] = useState<RoyaltyData>(DEFAULT_ROYALTY);
    const [activePanel, setActivePanel] = useState<'left' | 'center' | 'right' | null>(null);
    // Fetch published royalty data
    useEffect(() => {
        fetch('/api/royalty/current')
            .then(res => res.ok ? res.json() : DEFAULT_ROYALTY)
            .then((data: RoyaltyData) => {
                if (data && data.is_published) {
                    setRoyalty(data);
                }
            })
            .catch(() => {
                // Graceful fallback to default
            });
    }, []);

    // Panels definition
    const panels = [
        {
            key: 'left' as const,
            tag: 'Male Winner',
            title: 'MR. RICHSTEVE',
            subtitle: royalty.is_published && royalty.mr_name ? royalty.mr_name : 'Annual Ambassadorship',
            detail: royalty.is_published && royalty.mr_name
                ? `Academic Session ${royalty.academic_session}`
                : 'Celebrating poise, leadership, and exemplary character in our male scholars.',
            photo: royalty.mr_photo,
            alt: royalty.is_published && royalty.mr_name ? `Mr. Richsteve - ${royalty.mr_name}` : 'Mr. Richsteve Showcase',
        },
        {
            key: 'center' as const,
            tag: 'Annual Royalty',
            title: 'MR. & MISS RICHSTEVE',
            subtitle: royalty.academic_session || 'Annual Academic Showcase',
            detail: royalty.is_published
                ? 'Official Royalty Coronation · Richsteve Academy, Utonkon'
                : 'The premier student leadership and academic ambassadorship showcase.',
            photo: royalty.joint_photo,
            alt: `Mr. and Miss Richsteve ${royalty.academic_session}`,
        },
        {
            key: 'right' as const,
            tag: 'Female Winner',
            title: 'MISS RICHSTEVE',
            subtitle: royalty.is_published && royalty.miss_name ? royalty.miss_name : 'Annual Ambassadorship',
            detail: royalty.is_published && royalty.miss_name
                ? `Academic Session ${royalty.academic_session}`
                : 'Celebrating grace, scholastic distinction, and human dignity in our female scholars.',
            photo: royalty.miss_photo,
            alt: royalty.is_published && royalty.miss_name ? `Miss Richsteve - ${royalty.miss_name}` : 'Miss Richsteve Showcase',
        },
    ];

    // Compute width/height percentage per panel
    const getPanelStyle = (key: 'left' | 'center' | 'right') => {
        if (!activePanel) {
            return { flex: '1 1 33.333%' };
        }
        if (activePanel === key) {
            return { flex: '1 1 55%' };
        }
        return { flex: '1 1 22.5%' };
    };

    return (
        <div className="royalty-showcase-section">
            {/* Header presentation */}
            <div className="royalty-header-block">
                <p className="royalty-pre-eyebrow">Richsteve Academy</p>
                <span className="royalty-eyebrow">Our Annual Royalty</span>
                <h2 className="royalty-main-title">Mr. &amp; Miss Richsteve</h2>
                <div className="royalty-header-divider" aria-hidden="true" />
            </div>

            {/* Three-Panel Expanding Photographic Accordion */}
            <div
                className="royalty-accordion-container"
                onMouseLeave={() => setActivePanel(null)}
                role="region"
                aria-label="Mr. and Miss Richsteve Three-Panel Photographic Showcase"
            >
                {panels.map((panel) => {
                    const isExpanded = activePanel === panel.key;
                    const style = getPanelStyle(panel.key);

                    return (
                        <div
                            key={panel.key}
                            className={`royalty-panel royalty-panel-${panel.key} ${isExpanded ? 'is-expanded' : ''}`}
                            style={style}
                            onMouseEnter={() => setActivePanel(panel.key)}
                            onClick={() => setActivePanel(activePanel === panel.key ? null : panel.key)}
                            role="button"
                            tabIndex={0}
                            aria-expanded={isExpanded}
                            aria-label={`${panel.title}: ${panel.subtitle}`}
                            onKeyDown={(e) => {
                                if (e.key === 'Enter' || e.key === ' ') {
                                    e.preventDefault();
                                    setActivePanel(activePanel === panel.key ? null : panel.key);
                                }
                            }}
                        >
                            <img
                                src={royaltyPhotoURL(panel.photo)}
                                onError={showPlaceholderInstead}
                                alt={panel.alt}
                                className="royalty-panel-img"
                                loading="lazy"
                            />
                            <div className="royalty-panel-overlay" />
                            
                            <div className="royalty-panel-content">
                                <span className="royalty-tag">{panel.tag}</span>
                                <h3 className="royalty-title">{panel.title}</h3>
                                <p className="royalty-subtitle">{panel.subtitle}</p>
                                <p className="royalty-detail">{panel.detail}</p>
                            </div>
                        </div>
                    );
                })}
            </div>

        </div>
    );
}

