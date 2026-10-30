import { type CSSProperties, type ReactNode } from 'react';

interface FloatingIcon {
    id: string;
    label: string;
    svg: (color: string) => ReactNode;
    color: string;
    offsetY: number; // Vertical wave phase offset
    speed: number;
    size: number;
}

export const ICONS: FloatingIcon[] = [
    {
        id: 'book',
        label: 'Open Book',
        color: '#FED65B',
        offsetY: 0,
        speed: 1,
        size: 38,
        svg: (c) => (
            <svg width="38" height="38" viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H20v20H6.5a2.5 2.5 0 0 1-2.5-2.5Z"/>
                <path d="M6 6h10"/>
                <path d="M6 10h10"/>
                <path d="M6 14h6"/>
            </svg>
        ),
    },
    {
        id: 'grad-cap',
        label: 'Graduation Cap',
        color: '#002045',
        offsetY: 1.2,
        speed: 1.1,
        size: 42,
        svg: (c) => (
            <svg width="42" height="42" viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="M22 10v6M2 10l10-5 10 5-10 5z"/>
                <path d="M6 12v5c0 2 2 3 6 3s6-1 6-3v-5"/>
            </svg>
        ),
    },
    {
        id: 'pencil',
        label: 'Pencil',
        color: '#DDAF1F',
        offsetY: 2.1,
        speed: 0.95,
        size: 34,
        svg: (c) => (
            <svg width="34" height="34" viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="M17 3a2.85 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/>
                <path d="m15 5 4 4"/>
            </svg>
        ),
    },
    {
        id: 'letter-a',
        label: 'Alphabet A',
        color: '#002045',
        offsetY: 0.8,
        speed: 1.05,
        size: 36,
        svg: (c) => (
            <svg width="36" height="36" viewBox="0 0 24 24" fill="none">
                <text x="12" y="19" textAnchor="middle" fill={c} fontFamily="Montserrat, sans-serif" fontWeight="800" fontSize="22">A</text>
            </svg>
        ),
    },
    {
        id: 'symbol-pi',
        label: 'Math Pi',
        color: '#2563EB',
        offsetY: 2.8,
        speed: 1.15,
        size: 36,
        svg: (c) => (
            <svg width="36" height="36" viewBox="0 0 24 24" fill="none">
                <text x="12" y="19" textAnchor="middle" fill={c} fontFamily="Montserrat, serif" fontWeight="700" fontSize="22">π</text>
            </svg>
        ),
    },
    {
        id: 'ruler',
        label: 'Triangle Ruler',
        color: '#002045',
        offsetY: 1.5,
        speed: 1,
        size: 38,
        svg: (c) => (
            <svg width="38" height="38" viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="M21.3 15.3a2.4 2.4 0 0 1 0 3.4l-2.6 2.6a2.4 2.4 0 0 1-3.4 0L2.7 8.7a2.41 2.41 0 0 1 0-3.4l2.6-2.6a2.41 2.41 0 0 1 3.4 0Z"/>
                <path d="m14.5 12.5 2-2"/>
                <path d="m11.5 9.5 2-2"/>
                <path d="m8.5 6.5 2-2"/>
            </svg>
        ),
    },
    {
        id: 'number-one',
        label: 'Number 1',
        color: '#FED65B',
        offsetY: 3.2,
        speed: 1.05,
        size: 36,
        svg: (c) => (
            <svg width="36" height="36" viewBox="0 0 24 24" fill="none">
                <text x="12" y="19" textAnchor="middle" fill={c} fontFamily="Montserrat, sans-serif" fontWeight="800" fontSize="22">1</text>
            </svg>
        ),
    },
    {
        id: 'fountain-pen',
        label: 'Fountain Pen',
        color: '#002045',
        offsetY: 0.5,
        speed: 0.9,
        size: 36,
        svg: (c) => (
            <svg width="36" height="36" viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="m12 19 7-7 3 3-7 7-3-3z"/>
                <path d="m18 13-1.5-7.5L2 2l3.5 14.5L13 18"/>
                <path d="m2 2 7.586 7.586"/>
                <circle cx="11" cy="11" r="2"/>
            </svg>
        ),
    },
    {
        id: 'letter-b',
        label: 'Alphabet B',
        color: '#002045',
        offsetY: 2.2,
        speed: 1.1,
        size: 36,
        svg: (c) => (
            <svg width="36" height="36" viewBox="0 0 24 24" fill="none">
                <text x="12" y="19" textAnchor="middle" fill={c} fontFamily="Montserrat, sans-serif" fontWeight="800" fontSize="22">B</text>
            </svg>
        ),
    },
    {
        id: 'atom',
        label: 'Science Discovery',
        color: '#2563EB',
        offsetY: 1.8,
        speed: 1.2,
        size: 40,
        svg: (c) => (
            <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <circle cx="12" cy="12" r="2"/>
                <path d="M12 2C6.5 2 2 6.5 2 12s4.5 10 10 10 10-4.5 10-10S17.5 2 12 2"/>
                <path d="m4.93 4.93 14.14 14.14"/>
            </svg>
        ),
    },
    {
        id: 'math-divide',
        label: 'Division Symbol',
        color: '#DDAF1F',
        offsetY: 2.9,
        speed: 0.98,
        size: 36,
        svg: (c) => (
            <svg width="36" height="36" viewBox="0 0 24 24" fill="none" stroke={c} strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                <circle cx="12" cy="6" r="1.5" fill={c}/>
                <line x1="5" y1="12" x2="19" y2="12"/>
                <circle cx="12" cy="18" r="1.5" fill={c}/>
            </svg>
        ),
    },
    {
        id: 'letter-r',
        label: 'Alphabet R',
        color: '#FED65B',
        offsetY: 0.9,
        speed: 1.02,
        size: 36,
        svg: (c) => (
            <svg width="36" height="36" viewBox="0 0 24 24" fill="none">
                <text x="12" y="19" textAnchor="middle" fill={c} fontFamily="Montserrat, sans-serif" fontWeight="800" fontSize="22">R</text>
            </svg>
        ),
    },
];

export function FloatingEducationWave() {
    // Duplicate icons to create an uninterrupted, infinite horizontal conveyor belt
    const sequence = [...ICONS, ...ICONS];

    return (
        <aside className="floating-education-wave-section" aria-label="Decorative floating educational symbols">
            <div className="wave-top-crest" aria-hidden="true" />
            <div className="floating-icons-container">
                <div className="floating-icons-track">
                    {sequence.map((icon, idx) => {
                        const style: CSSProperties = {
                            ['--wave-delay' as any]: `${icon.offsetY}s`,
                            ['--wave-duration' as any]: `${3.2 / icon.speed}s`,
                        };
                        return (
                            <div
                                key={`${icon.id}-${idx}`}
                                className="floating-icon-item"
                                style={style}
                                title={icon.label}
                                aria-hidden="true"
                            >
                                <div className="floating-icon-bubble">
                                    {icon.svg(icon.color)}
                                </div>
                            </div>
                        );
                    })}
                </div>
            </div>
            <div className="wave-bottom-crest" aria-hidden="true" />
        </aside>
    );
}
