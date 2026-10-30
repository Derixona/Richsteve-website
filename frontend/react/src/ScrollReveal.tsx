import { type ReactNode, type CSSProperties } from 'react';
import { useScrollReveal } from './useScrollReveal';

export type RevealAnimation = 'fade-up' | 'fade-left' | 'fade-right' | 'scale-reveal' | 'stagger';

interface ScrollRevealProps {
    children: ReactNode;
    animation?: RevealAnimation;
    delay?: number;
    staggerDelay?: number;
    staggerIndex?: number;
    className?: string;
    style?: CSSProperties;
    as?: keyof HTMLElementTagNameMap;
}

export function ScrollReveal({
    children,
    animation = 'fade-up',
    delay = 0,
    staggerDelay,
    staggerIndex,
    className = '',
    style,
    as: Tag = 'div',
}: ScrollRevealProps) {
    const { ref, revealed } = useScrollReveal();

    const calculatedDelay = staggerDelay !== undefined
        ? staggerDelay
        : staggerIndex !== undefined
            ? staggerIndex * 90
            : delay;

    const inlineStyle: CSSProperties = {
        ...style,
        ...(calculatedDelay > 0 ? { transitionDelay: `${calculatedDelay}ms` } : {}),
    };

    const combinedClassName = `reveal-wrap reveal-${animation} ${revealed ? 'is-revealed' : ''} ${className}`.trim();

    // Use createElement or cast Tag
    const Component = Tag as any;

    return (
        <Component ref={ref} className={combinedClassName} style={inlineStyle}>
            {children}
        </Component>
    );
}
