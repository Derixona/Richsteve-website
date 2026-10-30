import { type ReactNode, type CSSProperties } from 'react';

export type PinColor = 'gold' | 'navy' | 'red' | 'blue';

export interface StickyPaperProps {
    children: ReactNode;
    rotation?: number; // In degrees, e.g. -1.8, 2.0
    pinColor?: PinColor;
    pinPosition?: 'top-center' | 'top-left' | 'top-right';
    className?: string;
    style?: CSSProperties;
    as?: keyof HTMLElementTagNameMap;
}

export function Pushpin({ color = 'gold', position = 'top-center' }: { color?: PinColor; position?: string }) {
    const pinColors: Record<PinColor, { head: string; highlight: string; rim: string }> = {
        gold: { head: '#FED65B', highlight: '#FFF5D1', rim: '#DDAF1F' },
        navy: { head: '#002045', highlight: '#34547B', rim: '#00132B' },
        red: { head: '#E04838', highlight: '#FFA49A', rim: '#B8281A' },
        blue: { head: '#2563EB', highlight: '#93C5FD', rim: '#1D4ED8' },
    };

    const c = pinColors[color] || pinColors.gold;

    return (
        <div className={`sticky-pushpin pin-${position}`} aria-hidden="true">
            <svg width="28" height="32" viewBox="0 0 28 32" fill="none" xmlns="http://www.w3.org/2000/svg">
                {/* Pin shadow on paper */}
                <ellipse cx="14" cy="28" rx="8" ry="3" fill="rgba(0, 32, 69, 0.22)" />
                {/* Needle point */}
                <path d="M14 18L14 27" stroke="#71717A" strokeWidth="2" strokeLinecap="round" />
                {/* Pin head base ring */}
                <ellipse cx="14" cy="18" rx="7" ry="2.5" fill={c.rim} />
                {/* Pin cylindrical neck */}
                <path d="M9 12C9 14.5 10 18 14 18C18 18 19 14.5 19 12L9 12Z" fill={c.head} />
                {/* Pin spherical head */}
                <circle cx="14" cy="10" r="7.5" fill={c.head} />
                {/* 3D Highlight reflection */}
                <ellipse cx="12" cy="7.5" rx="3" ry="2" fill={c.highlight} opacity="0.85" />
            </svg>
        </div>
    );
}

export function StickyPaperCard({
    children,
    rotation = 0,
    pinColor = 'gold',
    pinPosition = 'top-center',
    className = '',
    style,
    as: Tag = 'article',
}: StickyPaperProps) {
    const Component = Tag as any;

    const dynamicStyle: CSSProperties = {
        ...style,
        ['--paper-rotate' as any]: `${rotation}deg`,
    };

    return (
        <Component className={`sticky-paper-card ${className}`} style={dynamicStyle}>
            <Pushpin color={pinColor} position={pinPosition} />
            <div className="sticky-paper-content">{children}</div>
        </Component>
    );
}
