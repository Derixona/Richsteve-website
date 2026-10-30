import { cloneElement, isValidElement, useEffect, useId, useRef, useState, type ReactElement, type ReactNode } from 'react';
import { asset, href } from './types';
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
    useEffect(() => {
        const close = (e: KeyboardEvent) => {
            if (e.key === 'Escape')
                setOpen(false);
        };
        window.addEventListener('keydown', close);
        return () => window.removeEventListener('keydown', close);
    }, []);
    return <><a className="skip" href="#main">Skip to content</a><header className="site-header"><a className="brand" href={href('/')}><img src={asset('Rcculogo.png')} alt=""/><span><strong>Richsteve<br />Academy</strong><small>Utonkon · Benue State</small></span></a><button className="menu-toggle" aria-expanded={open} aria-controls="navigation" onClick={() => setOpen(!open)}>{open ? 'Close menu' : 'Menu'}</button><nav id="navigation" className={open ? 'open' : ''} aria-label="Main navigation">{[['Home', '/'], ['About', '/#about'], ['Academics', '/#academics'], ['Admissions', '/#admissions'], ['Gallery', '/gallery'], ['Contact', '/#contact'], ['Login', '/login']].map(([label, path]) => <a key={label} onClick={() => setOpen(false)} href={href(path)}>{label}</a>)}<a className="button" href={href('/#apply')} onClick={() => setOpen(false)}>Apply Now</a></nav></header><main id="main">{children}</main><FloatingEducationWave /><footer><h2>A place to learn. A future to shape.</h2><p>Richsteve Academy Nursery/Primary Comprehensive College, Utonkon, Ado L.G.A., Benue State</p><nav aria-label="Footer">{[['Home', '/'], ['Gallery', '/gallery'], ['Login', '/login'], ['Feedback', '/feedback']].map(([label, path]) => <a key={label} href={href(path)}>{label}</a>)}</nav><p><a href="tel:+2348065599250">+234-806-559-9250</a> · <a href="mailto:richsteve503@gmail.com">richsteve503@gmail.com</a></p><small>© {new Date().getFullYear()} Richsteve Academy · Learning with purpose</small></footer></>;
}
