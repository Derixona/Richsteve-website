export async function submit<T>(path: string, body: FormData | Record<string, unknown>): Promise<T> {
    if (!path.startsWith('/') || path.startsWith('//'))
        throw new Error('Invalid request destination.');
    let response: Response;
    try {
        response = await fetch(path, { method: 'POST', credentials: 'same-origin', headers: body instanceof FormData ? { Accept: 'application/json' } : { Accept: 'application/json', 'Content-Type': 'application/json' }, body: body instanceof FormData ? body : JSON.stringify(body) });
    }
    catch {
        throw new Error('Unable to connect. Check your connection before trying again. If you submitted an application, contact the office before resubmitting.');
    }
    const result = await response.json().catch(() => null);
    if (!response.ok)
        throw new Error(result?.error || result?.message || (response.status === 429 ? 'Too many attempts. Please wait before trying again.' : 'The request could not be completed. Please try again.'));
    if (!result)
        throw new Error('The server returned an unexpected response. Please contact the office before resubmitting.');
    return result as T;
}
/**
 * submit, for a body with files in it: fetch cannot report upload progress, so this
 * uses XMLHttpRequest and calls onProgress with 0-100 as the bytes leave the browser.
 */
export function submitWithProgress<T>(path: string, body: FormData, onProgress: (percent: number) => void): Promise<T> {
    if (!path.startsWith('/') || path.startsWith('//'))
        return Promise.reject(new Error('Invalid request destination.'));
    return new Promise<T>((resolve, reject) => {
        const xhr = new XMLHttpRequest();
        xhr.open('POST', path);
        xhr.withCredentials = true;
        xhr.setRequestHeader('Accept', 'application/json');
        xhr.upload.onprogress = e => {
            if (e.lengthComputable)
                onProgress(Math.round((e.loaded / e.total) * 100));
        };
        xhr.onerror = () => reject(new Error('Unable to connect. Your application may not have been submitted. Check your connection before trying again, or contact the office.'));
        xhr.onload = () => {
            let result: { error?: string; message?: string } | null = null;
            try {
                result = JSON.parse(xhr.responseText);
            }
            catch {
                result = null;
            }
            if (xhr.status < 200 || xhr.status >= 300) {
                reject(new Error(result?.error || result?.message || (xhr.status === 429 ? 'Too many attempts. Please wait before trying again.' : 'The request could not be completed. Please try again.')));
                return;
            }
            if (!result) {
                reject(new Error('The server returned an unexpected response. Please contact the office before resubmitting.'));
                return;
            }
            resolve(result as T);
        };
        xhr.send(body);
    });
}
export function portalDestination(value: string): string {
    const allowed = ['/admin/dashboard', '/admin-staff/dashboard', '/teacher/dashboard', '/student/dashboard', '/parent/dashboard'];
    if (!allowed.includes(value))
        throw new Error('Your account has no recognized portal. Contact the school office.');
    return value;
}
export async function request<T>(path: string, method = 'GET', body?: FormData | Record<string, unknown>, signal?: AbortSignal): Promise<T> {
    if (!path.startsWith('/') || path.startsWith('//'))
        throw new Error('Invalid request destination.');
    let response: Response;
    try {
        response = await fetch(path, { method, credentials: 'same-origin', cache: 'no-store', signal, headers: body && !(body instanceof FormData) ? { 'Content-Type': 'application/json', Accept: 'application/json' } : { Accept: 'application/json' }, body: body instanceof FormData ? body : body ? JSON.stringify(body) : undefined });
    }
    catch (error) {
        if ((error as Error).name === 'AbortError')
            throw error;
        throw new Error('Unable to connect. Your changes have not been confirmed. Please try again.');
    }
    const result = await response.json().catch(() => { throw new Error('The server returned an unreadable response. Your changes have not been confirmed.'); });
    if (!response.ok) {
        const detail = Array.isArray(result?.errors) ? ' ' + result.errors.map((e: {
            error?: string;
            message?: string;
        }) => e.error || e.message || JSON.stringify(e)).join('; ') : '';
        throw new Error((result?.error || (response.status === 401 ? 'Your session has expired. Please sign in again.' : response.status === 403 ? 'You do not have permission to perform this action.' : 'The request could not be completed.')) + detail);
    }
    return result as T;
}
