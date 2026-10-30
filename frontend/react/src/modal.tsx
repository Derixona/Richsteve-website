import { useEffect, useRef, type ReactNode } from 'react';
export function Modal({ title, children, onClose }: {
    title: string;
    children: ReactNode;
    onClose: () => void;
}) {
    const ref = useRef<HTMLDialogElement>(null);
    useEffect(() => { const previous = document.activeElement as HTMLElement; ref.current?.showModal(); return () => { ref.current?.close(); previous?.focus(); }; }, []);
    return <dialog ref={ref} aria-labelledby="dialog-title" onCancel={e => { e.preventDefault(); onClose(); }}><div className="dialog-header"><h2 id="dialog-title">{title}</h2><button className="secondary" onClick={onClose} aria-label="Close dialog">×</button></div>{children}</dialog>;
}
