/** The registration form's drag-and-drop upload card, with strict type and size checks and a preview. */
import { el, svgEl, show } from '../core/dom.js';

function matchesAccept(file, accept) {
    const ext = '.' + (file.name.split('.').pop() || '').toLowerCase();
    const mime = file.type.toLowerCase();
    return accept.split(',').map(s => s.trim().toLowerCase()).some(type => {
        if (type.startsWith('.')) return ext === type;
        if (type.endsWith('/*')) return mime.startsWith(type.replace('/*', ''));
        return mime === type;
    });
}

/**
 * options: id, name, heading, subtext, dropText, maxSizeNotice, accept, maxSizeBytes,
 * replaceText, removeText, onChange(file|null), onError(message)
 */
export function createFileUpload(options) {
    const { id, name, heading, subtext, dropText, maxSizeNotice, accept, maxSizeBytes, replaceText, removeText, onChange, onError } = options;
    const label = el('label', { for: id, class: 'sr-only' }, heading);
    const input = el('input', { id, name, type: 'file', accept, 'aria-label': heading, style: { display: 'none' } });
    const status = el('div', { id: `${id}-status`, class: 'sr-only', role: 'status', 'aria-live': 'polite' });
    const host = el('div');
    const wrap = el('div', { class: 'upload-component-wrap' }, label, input, status, host);
    const hintId = `${id}-hint`;
    let file = null, previewUrl = '', browseBtnRef = null, replaceBtnRef = null;

    function restoreInputFile(saved) {
        if (!saved) {
            input.value = '';
            return;
        }
        try {
            const dt = new DataTransfer();
            dt.items.add(saved);
            input.files = dt.files;
        } catch {
            // Best-effort sync back to the previous valid file.
        }
    }

    function setFile(next, { announce = true, focusTarget = null } = {}) {
        if (previewUrl) URL.revokeObjectURL(previewUrl);
        previewUrl = next ? URL.createObjectURL(next) : '';
        file = next;
        if (announce) {
            status.textContent = next ? `${next.name} selected` : 'file removed';
        }
        render(focusTarget);
        onChange(next);
    }
    function accepted(selected) {
        if (selected.size > maxSizeBytes) {
            onError(`File exceeds the maximum allowed size of ${(maxSizeBytes / (1024 * 1024)).toFixed(0)} MB.`);
            return false;
        }
        if (!matchesAccept(selected, accept)) {
            onError(`Invalid file format. Please upload a file matching: ${accept}`);
            return false;
        }
        onError('');
        return true;
    }
    input.addEventListener('change', () => {
        const chosen = input.files?.[0];
        if (!chosen) return;
        if (accepted(chosen)) setFile(chosen, { focusTarget: 'replace' });
        else restoreInputFile(file);
    });
    const browse = () => input.click();

    function uploadCard() {
        const cleanHeading = heading.replace(/\s*\*\s*$/, '').trim();
        const browseBtn = el('button', {
            type: 'button',
            class: 'upload-browse-btn',
            'aria-label': `Browse Files: ${cleanHeading} (required)`,
            'aria-describedby': hintId,
            onClick: e => { e.stopPropagation(); browse(); },
        }, 'Browse Files');
        browseBtnRef = browseBtn;
        replaceBtnRef = null;

        const zone = el('div', {
            class: 'upload-dropzone',
            onClick: browse,
            onDragover: e => { e.preventDefault(); e.stopPropagation(); zone.classList.add('is-drag-over'); },
            onDragleave: e => { e.preventDefault(); e.stopPropagation(); zone.classList.remove('is-drag-over'); },
            onDrop: e => {
                e.preventDefault(); e.stopPropagation();
                zone.classList.remove('is-drag-over');
                const dropped = e.dataTransfer.files?.[0];
                if (dropped && accepted(dropped)) {
                    restoreInputFile(dropped);
                    setFile(dropped, { focusTarget: 'replace' });
                }
            },
        },
            el('div', { class: 'upload-icon-circle', 'aria-hidden': 'true' },
                svgEl('svg', { width: 36, height: 36, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': 2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' },
                    svgEl('path', { d: 'M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2' }), svgEl('polyline', { points: '7 9 12 4 17 9' }), svgEl('line', { x1: 12, y1: 4, x2: 12, y2: 16 }))),
            el('p', { class: 'upload-instruction' }, dropText, maxSizeNotice ? el('span', { class: 'upload-max-size' }, maxSizeNotice) : null),
            browseBtn);
        return el('div', { class: 'upload-card-outer' }, el('div', { class: 'upload-card-inner' },
            el('div', { class: 'upload-card-header' }, el('h4', { class: 'upload-heading' }, heading), el('p', { id: hintId, class: 'upload-subtext' }, subtext)), zone));
    }
    function preview() {
        const isPdf = file.type === 'application/pdf';
        const replaceBtn = el('button', { type: 'button', class: 'secondary', onClick: browse }, replaceText);
        const removeBtn = el('button', {
            type: 'button',
            class: 'secondary',
            onClick: () => {
                input.value = '';
                setFile(null, { focusTarget: 'browse' });
                onError('');
            },
        }, removeText);
        replaceBtnRef = replaceBtn;
        browseBtnRef = null;
        return el('div', { class: 'upload-preview-container' },
            el('div', { class: name === 'avatar' ? 'passport-preview' : 'result-preview' },
                !isPdf ? el('img', { src: previewUrl, alt: `${heading} preview` }) :
                    el('div', { class: 'pdf-card-preview' },
                        el('span', { class: 'pdf-badge' }, 'PDF Document'),
                        el('span', { class: 'pdf-filename', title: file.name }, file.name),
                        el('span', { class: 'status-success', style: { fontSize: '0.78rem' } }, '✓ Uploaded successfully'),
                        el('a', { class: 'button secondary', href: previewUrl, target: '_blank', rel: 'noopener noreferrer', style: { padding: '6px 12px', minHeight: '32px', fontSize: '0.8rem' } }, 'View Document'))),
            el('div', { class: 'upload-meta-row' },
                el('span', { class: 'status-success' }, '✓ Uploaded successfully'),
                el('small', null, `${file.name} (${(file.size / 1024).toFixed(0)} KB)`),
                el('div', { class: 'actions', style: { marginTop: '8px' } }, replaceBtn, removeBtn)));
    }
    function render(focusTarget = null) {
        show(host, file ? preview() : uploadCard());
        if (focusTarget === 'replace' && replaceBtnRef) replaceBtnRef.focus();
        else if (focusTarget === 'browse' && browseBtnRef) browseBtnRef.focus();
    }
    render();
    return { node: wrap, get file() { return file; } };
}
