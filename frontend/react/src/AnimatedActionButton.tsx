import { useState, useRef, useEffect, type ReactNode, type MouseEvent, type KeyboardEvent } from 'react';

export interface AnimatedActionButtonProps {
    type?: 'submit' | 'button' | 'reset';
    className?: string;
    disabled?: boolean;
    loading?: boolean;
    isLoading?: boolean;
    loadingText?: string;
    loadingLabel?: string;
    success?: boolean;
    isSuccess?: boolean;
    successText?: string;
    successLabel?: string;
    label?: string;
    shake?: boolean;
    onShakeEnd?: () => void;
    onClick?: (e: MouseEvent<HTMLButtonElement>) => void;
    children?: ReactNode;
    ariaLabel?: string;
}

interface Ripple {
    id: number;
    x: number;
    y: number;
    size: number;
}

/**
 * AnimatedActionButton implements Phase 25 & Phase 26.1 Button Text Transitions:
 * - Staggered letter exit animation on click (letters move upward slightly & fade out)
 * - Real loading spinner & processing message ("Signing In..." / "Submitting...")
 * - Success state checkmark & message ("Login Successful" / "Registration Submitted")
 * - Smooth error recovery restoring original text
 * - Liquid Gold ripple and shimmer styling preserved
 * - Full accessibility and prefers-reduced-motion support
 */
export function AnimatedActionButton({
    type = 'submit',
    className = '',
    disabled = false,
    loading,
    isLoading,
    loadingText,
    loadingLabel,
    success,
    isSuccess,
    successText,
    successLabel,
    label,
    shake = false,
    onShakeEnd,
    onClick,
    children,
    ariaLabel,
}: AnimatedActionButtonProps) {
    const isBusy = Boolean(loading ?? isLoading);
    const hasSucceeded = Boolean(success ?? isSuccess);
    const activeLoadingText = loadingLabel || loadingText || 'Processing...';
    const activeSuccessText = successLabel || successText || 'Success!';

    const [ripples, setRipples] = useState<Ripple[]>([]);
    const [isPressed, setIsPressed] = useState(false);
    const [isAnimatingText, setIsAnimatingText] = useState(false);
    const buttonRef = useRef<HTMLButtonElement>(null);
    const timeoutIdsRef = useRef<number[]>([]);

    useEffect(() => {
        return () => {
            timeoutIdsRef.current.forEach(id => window.clearTimeout(id));
        };
    }, []);

    // If request completes or errors out, stop text exit animation
    useEffect(() => {
        if (!isBusy) {
            setIsAnimatingText(false);
        }
    }, [isBusy]);

    const createRipple = (clientX?: number, clientY?: number) => {
        const button = buttonRef.current;
        if (!button) return;

        const rect = button.getBoundingClientRect();
        let x: number;
        let y: number;

        if (clientX !== undefined && clientY !== undefined && clientX > 0 && clientY > 0) {
            x = clientX - rect.left;
            y = clientY - rect.top;
        } else {
            // Keyboard activation: originate ripple from button center
            x = rect.width / 2;
            y = rect.height / 2;
        }

        const size = Math.max(rect.width, rect.height) * 2;
        const rippleId = Date.now() + Math.random();

        setRipples(prev => [...prev.slice(-3), { id: rippleId, x, y, size }]);

        const timer = window.setTimeout(() => {
            setRipples(prev => prev.filter(r => r.id !== rippleId));
        }, 650);
        timeoutIdsRef.current.push(timer);
    };

    const handleMouseDown = (e: MouseEvent<HTMLButtonElement>) => {
        if (disabled || isBusy || hasSucceeded) return;
        setIsPressed(true);
        setIsAnimatingText(true);
        createRipple(e.clientX, e.clientY);
    };

    const handleMouseUp = () => {
        setIsPressed(false);
    };

    const handleMouseLeave = () => {
        setIsPressed(false);
    };

    const handleKeyDown = (e: KeyboardEvent<HTMLButtonElement>) => {
        if (e.key === ' ' || e.key === 'Enter') {
            if (disabled || isBusy || hasSucceeded) return;
            setIsPressed(true);
            setIsAnimatingText(true);
            createRipple();
        }
    };

    const handleKeyUp = (e: KeyboardEvent<HTMLButtonElement>) => {
        if (e.key === ' ' || e.key === 'Enter') {
            setIsPressed(false);
        }
    };

    const handleClick = (e: MouseEvent<HTMLButtonElement>) => {
        if (disabled || isBusy || hasSucceeded) {
            e.preventDefault();
            return;
        }
        setIsAnimatingText(true);
        if (onClick) {
            onClick(e);
        }
    };

    const handleAnimationEnd = (e: React.AnimationEvent<HTMLButtonElement>) => {
        if (e.animationName === 'liquidGoldShake' && onShakeEnd) {
            onShakeEnd();
        }
    };

    const isDisabled = disabled || isBusy || hasSucceeded;

    // Determine string content for staggered letter rendering
    const textContent = typeof label === 'string'
        ? label
        : typeof children === 'string'
        ? children
        : '';
    const letters = textContent ? textContent.split('') : [];

    return (
        <button
            ref={buttonRef}
            type={type}
            disabled={isDisabled}
            aria-busy={isBusy ? 'true' : undefined}
            aria-label={ariaLabel || textContent || undefined}
            className={`liquid-gold-btn ${className} ${isPressed ? 'is-pressed' : ''} ${shake ? 'has-shake' : ''} ${isAnimatingText ? 'is-text-animating' : ''}`.trim()}
            onMouseDown={handleMouseDown}
            onMouseUp={handleMouseUp}
            onMouseLeave={handleMouseLeave}
            onKeyDown={handleKeyDown}
            onKeyUp={handleKeyUp}
            onClick={handleClick}
            onAnimationEnd={handleAnimationEnd}
        >
            {/* Liquid Gold Ripple Elements */}
            {ripples.map(r => (
                <span
                    key={r.id}
                    className="liquid-gold-ripple"
                    style={{
                        left: `${r.x}px`,
                        top: `${r.y}px`,
                        width: `${r.size}px`,
                        height: `${r.size}px`,
                    }}
                />
            ))}

            {/* Button Content Wrapper */}
            <span className="liquid-gold-content">
                {isBusy ? (
                    <span className="liquid-gold-loading-wrap">
                        <span className="liquid-gold-spinner" aria-hidden="true" />
                        <span className="liquid-gold-status-text">{activeLoadingText}</span>
                    </span>
                ) : hasSucceeded ? (
                    <span className="liquid-gold-success-wrap">
                        <svg
                            className="liquid-gold-checkmark"
                            viewBox="0 0 24 24"
                            fill="none"
                            aria-hidden="true"
                        >
                            <polyline points="20 6 9 17 4 12" />
                        </svg>
                        <span className="liquid-gold-status-text">{activeSuccessText}</span>
                    </span>
                ) : letters.length > 0 ? (
                    <span className="staggered-text-wrap" aria-hidden="true">
                        {letters.map((char, idx) => (
                            <span
                                key={idx}
                                className="animated-letter"
                                style={{
                                    animationDelay: `${idx * 22}ms`,
                                    transitionDelay: `${idx * 16}ms`,
                                }}
                            >
                                {char === ' ' ? '\u00A0' : char}
                            </span>
                        ))}
                    </span>
                ) : (
                    children || label
                )}
            </span>
        </button>
    );
}

