import { cloneElement, isValidElement, useEffect, useId, useRef, useState, type ReactElement, type ReactNode } from 'react';
import { contactEmail, asset, href } from './types';
import { FloatingEducationWave } from './FloatingEducationWave';
export function Notice({ children, error = false }: {
    children: ReactNode;
    error?: boolean;
}) {
    const ref = useRef<HTMLDivElement>(null);
    useEffect(() => { ref.current?.focus(); }, [children]);
    return <div ref={ref} tabIndex={-1} role={error ? 'alert' : 'status'} className={`notice ${error ? 'error' : ''}`}>{children}</div>;
}
export function Field({ label, children, hint }: {
    label: string;
    children: ReactNode;
    hint?: string;
}) {
    const id = useId();
    const control = isValidElement(children) && typeof children.type === 'string' && ['input', 'select', 'textarea'].includes(children.type)
        ? cloneElement(children as ReactElement<Record<string, unknown>>, { 'aria-labelledby': `${id}-label`, 'aria-describedby': hint ? `${id}-hint` : undefined }) : children;
    return <label className="field"><span id={`${id}-label`}>{label}</span>{control}{hint && <small id={`${id}-hint`}>{hint}</small>}</label>;
}
export function Title({ eyebrow, title, children }: {
    eyebrow: string;
    title: ReactNode;
    children?: ReactNode;
}) { return <header className="page-title"><p className="eyebrow">{eyebrow}</p><h1>{title}</h1><p>{children}</p></header>; }
export function Photo({ name, alt, className }: {
    name: string;
    alt: string;
    className?: string;
}) {
    const [failed, setFailed] = useState(false);
    return failed ? <div className={`image-fallback ${className || ''}`} role="img" aria-label={alt}>{alt} · image unavailable</div> : <img className={className} src={asset(name)} alt={alt} loading="lazy" onError={() => setFailed(true)}/>;
}
export function Layout({ children }: {
    children: ReactNode;
}) {
    const [open, setOpen] = useState(false);
    const navRef = useRef<HTMLElement>(null);
    const toggleRef = useRef<HTMLButtonElement>(null);

    useEffect(() => {
        const onKeyDown = (e: KeyboardEvent) => {
            if (e.key === 'Escape' && open) {
                setOpen(false);
                toggleRef.current?.focus();
            }
        };
        const onPointerDown = (e: MouseEvent | TouchEvent) => {
            if (!open) return;
            const target = e.target as Node;
            if (navRef.current && !navRef.current.contains(target) &&
                toggleRef.current && !toggleRef.current.contains(target)) {
                setOpen(false);
            }
        };
        window.addEventListener('keydown', onKeyDown);
        document.addEventListener('pointerdown', onPointerDown);
        return () => {
            window.removeEventListener('keydown', onKeyDown);
            document.removeEventListener('pointerdown', onPointerDown);
        };
    }, [open]);

    return (
        <>
            <a className="skip" href="#main">Skip to content</a>
            <header className="site-header">
                <a className="brand" href={href('/')}>
                    <img src={asset('Rcculogo.png')} alt="Richsteve Academy crest" />
                    <span>
                        <strong>Richsteve<br />Academy</strong>
                        <small>Utonkon · Benue State</small>
                    </span>
                </a>
                <button
                    ref={toggleRef}
                    className="menu-toggle"
                    aria-expanded={open}
                    aria-controls="navigation"
                    aria-label={open ? 'Close navigation menu' : 'Open navigation menu'}
                    onClick={() => setOpen(!open)}
                >
                    <span className="menu-toggle-icon" aria-hidden="true">{open ? '✕' : '☰'}</span>
                    <span className="menu-toggle-text">{open ? 'Close' : 'Menu'}</span>
                </button>
                {open && (
                    <div
                        className="mobile-nav-backdrop"
                        onClick={() => setOpen(false)}
                        aria-hidden="true"
                    />
                )}
                <nav
                    ref={navRef}
                    id="navigation"
                    className={`site-nav ${open ? 'open' : ''}`}
                    aria-label="Main navigation"
                >
                    {[
                        ['Home', '/'],
                        ['About', '/about'],
                        ['Academics', '/academics'],
                        ['Admissions', '/admissions'],
                        ['Gallery', '/gallery'],
                        ['Contact', '/contact'],
                        ['Login', '/login']
                    ].map(([label, path]) => (
                        <a
                            key={label}
                            onClick={() => setOpen(false)}
                            href={href(path)}
                        >
                            {label}
                        </a>
                    ))}
                    <a
                        className="button nav-apply-btn"
                        href={href('/apply')}
                        onClick={() => setOpen(false)}
                    >
                        Apply Now
                    </a>
                </nav>
            </header>
            <main id="main">{children}</main>
            <FloatingEducationWave />
            <footer>
                <h2>A place to learn. A future to shape.</h2>
                <p>Richsteve Academy Nursery/Primary Comprehensive College, Utonkon, Ado L.G.A., Benue State</p>
                <nav aria-label="Footer">
                    {[
                        ['Home', '/'],
                        ['About', '/about'],
                        ['Academics', '/academics'],
                        ['Admissions', '/admissions'],
                        ['Apply', '/apply'],
                        ['Gallery', '/gallery'],
                        ['Contact', '/contact'],
                        ['Login', '/login'],
                        ['Feedback', '/feedback']
                    ].map(([label, path]) => (
                        <a key={label} href={href(path)}>{label}</a>
                    ))}
                </nav>
                <p>
                    <a href="tel:+2348065599250">+234-806-559-9250</a> ·{' '}
                    <a href={`mailto:${contactEmail()}`}>{contactEmail()}</a>
                </p>
                <small>© {new Date().getFullYear()} Richsteve Academy · Learning with purpose</small>
            </footer>
        </>
    );
}
