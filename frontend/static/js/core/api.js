/** JSON requests to this same server. Session cookies carry authentication; nothing is stored in the browser. */
function guardPath(path) {
    if (!path.startsWith('/') || path.startsWith('//')) throw new Error('Invalid request destination.');
}

export async function submit(path, body) {
    guardPath(path);
    const isForm = body instanceof FormData;
    let response;
    try {
        response = await fetch(path, { method: 'POST', credentials: 'same-origin', headers: isForm ? { Accept: 'application/json' } : { Accept: 'application/json', 'Content-Type': 'application/json' }, body: isForm ? body : JSON.stringify(body) });
    } catch {
        throw new Error('Unable to connect. Check your connection before trying again. If you submitted an application, contact the office before resubmitting.');
    }
    const result = await response.json().catch(() => null);
    if (!response.ok) throw new Error(result?.error || result?.message || (response.status === 429 ? 'Too many attempts. Please wait before trying again.' : 'The request could not be completed. Please try again.'));
    if (!result) throw new Error('The server returned an unexpected response. Please contact the office before resubmitting.');
    return result;
}

/** submit() for a body with files: XMLHttpRequest, because fetch cannot report upload progress. */
export function submitWithProgress(path, body, onProgress) {
    try { guardPath(path); } catch (error) { return Promise.reject(error); }
    return new Promise((resolve, reject) => {
        const xhr = new XMLHttpRequest();
        xhr.open('POST', path);
        xhr.withCredentials = true;
        xhr.setRequestHeader('Accept', 'application/json');
        xhr.upload.onprogress = e => { if (e.lengthComputable) onProgress(Math.round((e.loaded / e.total) * 100)); };
        xhr.onerror = () => reject(new Error('Unable to connect. Your application may not have been submitted. Check your connection before trying again, or contact the office.'));
        xhr.onload = () => {
            let result = null;
            try { result = JSON.parse(xhr.responseText); } catch { result = null; }
            if (xhr.status < 200 || xhr.status >= 300) {
                reject(new Error(result?.error || result?.message || (xhr.status === 429 ? 'Too many attempts. Please wait before trying again.' : 'The request could not be completed. Please try again.')));
                return;
            }
            if (!result) { reject(new Error('The server returned an unexpected response. Please contact the office before resubmitting.')); return; }
            resolve(result);
        };
        xhr.send(body);
    });
}

const PORTALS = ['/admin/dashboard', '/admin-staff/dashboard', '/teacher/dashboard', '/parent/dashboard'];

/** Only ever navigates to a known portal, whatever the response says. */
export function portalDestination(value) {
    if (!PORTALS.includes(value)) throw new Error('Your account has no recognized portal. Contact the school office.');
    return value;
}

/**
 * Safely resolves a local return path matching the authenticated role's portal scope.
 * Defends against open redirects, cross-portal tampering, and malformed inputs.
 */
export function safeReturnPath(returnTo, portal) {
    if (!returnTo || typeof returnTo !== 'string') return portal;
    if (/[\x00-\x1f\x7f]/.test(returnTo)) return portal;
    const trimmed = returnTo.trim();
    if (!trimmed.startsWith('/') || trimmed.startsWith('//') || trimmed.includes('\\')) return portal;

    let parsed;
    try {
        parsed = new URL(trimmed, 'https://richsteveschool.com.ng');
    } catch {
        return portal;
    }
    if (parsed.origin !== 'https://richsteveschool.com.ng') return portal;

    const pathname = parsed.pathname;
    if (pathname === '/login' || pathname === '/logout' || pathname === '/') return portal;

    // Must match the role's authorized portal prefix
    // E.g. portal '/student/dashboard' requires pathname to start with '/student/'
    // portal '/admin-staff/dashboard' requires pathname to start with '/admin-staff/'
    const portalPrefix = portal.slice(0, portal.lastIndexOf('/') + 1);
    if (!portalPrefix || !pathname.startsWith(portalPrefix)) return portal;

    return pathname + parsed.search;
}

async function performRequest(path, method = 'GET', body, signal) {
    guardPath(path);
    const isForm = body instanceof FormData;
    let response;
    try {
        response = await fetch(path, { method, credentials: 'same-origin', cache: 'no-store', signal, headers: body && !isForm ? { 'Content-Type': 'application/json', Accept: 'application/json' } : { Accept: 'application/json' }, body: isForm ? body : body ? JSON.stringify(body) : undefined });
    } catch (error) {
        if (error.name === 'AbortError') throw error;
        throw new Error('Unable to connect. Your changes have not been confirmed. Please try again.');
    }
    const result = await response.json().catch(() => { throw new Error('The server returned an unreadable response. Your changes have not been confirmed.'); });
    if (!response.ok) {
        const detail = Array.isArray(result?.errors) ? ' ' + result.errors.map(e => e.error || e.message || JSON.stringify(e)).join('; ') : '';
        const failure = new Error((result?.error || (response.status === 401 ? 'Your session has expired. Please sign in again.' : response.status === 403 ? 'You do not have permission to perform this action.' : 'The request could not be completed.')) + detail);
        // Structured fields ride along so callers can react to the KIND of
        // refusal (e.g. the fee-outstanding result lock) without matching on
        // message text, which is written for humans and may be reworded.
        failure.status = response.status;
        failure.code = result?.code || '';
        failure.outstanding = result?.outstanding;
        throw failure;
    }
    return result;
}

// Balanced lifecycle events let portals show immediate progress without changing
// request semantics. No retries, early success, response cache or write coalescing.
let requestSequence = 0;
export async function request(path, method = 'GET', body, signal) {
    guardPath(path);
    const id = ++requestSequence;
    const quiet = method === 'GET' && (path.startsWith('/api/notifications') || path === '/academic/current');
    const notify = phase => {
        if (!quiet && typeof document !== 'undefined' && typeof CustomEvent !== 'undefined')
            document.dispatchEvent(new CustomEvent(`rccu:request-${phase}`, { detail: { id, method } }));
    };
    notify('start');
    try { return await performRequest(path, method, body, signal); }
    finally { notify('end'); }
}
