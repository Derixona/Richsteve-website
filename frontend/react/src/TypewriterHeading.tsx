import { useEffect, useState, useMemo } from 'react';

export interface TypewriterHeadingProps {
    messages?: string[];
    typingSpeed?: number;
    deletingSpeed?: number;
    pauseDurations?: {
        firstMessage?: number;
        secondMessage?: number;
        beforeRestart?: number;
    };
    className?: string;
}

const DEFAULT_MESSAGES = ['Welcome back', 'Welcome to Richsteve School'];

export function TypewriterHeading({
    messages = DEFAULT_MESSAGES,
    typingSpeed = 85,
    deletingSpeed = 48,
    pauseDurations = {
        firstMessage: 1500,
        secondMessage: 2000,
        beforeRestart: 300,
    },
    className = '',
}: TypewriterHeadingProps) {
    // Check user's reduced-motion preference
    const [reducedMotion, setReducedMotion] = useState(false);

    useEffect(() => {
        if (typeof window === 'undefined') return;
        const mq = window.matchMedia('(prefers-reduced-motion: reduce)');
        setReducedMotion(mq.matches);

        const listener = (e: MediaQueryListEvent) => setReducedMotion(e.matches);
        mq.addEventListener('change', listener);
        return () => mq.removeEventListener('change', listener);
    }, []);

    // Animation state
    const [messageIndex, setMessageIndex] = useState(0);
    const [charCount, setCharCount] = useState(0);
    const [mode, setMode] = useState<'typing' | 'pausing' | 'deleting'>('typing');

    const currentMessage = messages[messageIndex % messages.length] || '';
    const longestMessage = useMemo(
        () => messages.reduce((a, b) => (a.length > b.length ? a : b), ''),
        [messages]
    );

    // Controlled typing / deleting / pausing loop
    useEffect(() => {
        if (reducedMotion) return;

        let timerId: ReturnType<typeof setTimeout>;

        if (mode === 'typing') {
            if (charCount < currentMessage.length) {
                timerId = setTimeout(() => {
                    setCharCount((prev) => prev + 1);
                }, typingSpeed);
            } else {
                // Completed typing current message -> pause
                setMode('pausing');
            }
        } else if (mode === 'pausing') {
            const pauseTime =
                messageIndex === 0
                    ? pauseDurations.firstMessage ?? 1500
                    : pauseDurations.secondMessage ?? 2000;

            timerId = setTimeout(() => {
                setMode('deleting');
            }, pauseTime);
        } else if (mode === 'deleting') {
            if (charCount > 0) {
                timerId = setTimeout(() => {
                    setCharCount((prev) => prev - 1);
                }, deletingSpeed);
            } else {
                // Completed deleting -> advance to next message
                timerId = setTimeout(() => {
                    setMessageIndex((prev) => (prev + 1) % messages.length);
                    setMode('typing');
                }, pauseDurations.beforeRestart ?? 300);
            }
        }

        return () => clearTimeout(timerId);
    }, [
        charCount,
        mode,
        messageIndex,
        currentMessage,
        messages.length,
        reducedMotion,
        typingSpeed,
        deletingSpeed,
        pauseDurations.firstMessage,
        pauseDurations.secondMessage,
        pauseDurations.beforeRestart,
    ]);

    // If reduced-motion is requested, show final welcoming message statically
    if (reducedMotion) {
        return (
            <span className={`typewriter-heading ${className}`}>
                Welcome to Richsteve School
            </span>
        );
    }

    const displayedText = currentMessage.slice(0, charCount);

    return (
        <span className={`typewriter-heading ${className}`}>
            {/* Screen reader static label prevents disruptive live-character announcements */}
            <span className="sr-only">Welcome to Richsteve School</span>

            {/* Visual animated typewriter presentation */}
            <span aria-hidden="true" className="typewriter-visual-wrap">
                <span className="typewriter-ghost" aria-hidden="true">
                    {longestMessage}
                </span>
                <span className="typewriter-active-text">
                    {displayedText}
                    <span className="typewriter-cursor" aria-hidden="true">
                        |
                    </span>
                </span>
            </span>
        </span>
    );
}
