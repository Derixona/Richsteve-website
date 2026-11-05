/** Light/dark preference: the same storage keys and rules the inline head script reads. */
const KEY = 'rccu-theme-preference';
const LEGACY = 'rccu-dashboard-theme';

const listeners = new Set();
const media = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;
const systemTheme = () => (media && media.matches ? 'dark' : 'light');

function storedManual() {
    try {
        const pref = localStorage.getItem(KEY);
        if (pref === 'light' || pref === 'dark') return pref;
        const legacy = localStorage.getItem(LEGACY);
        if (legacy === 'light' || legacy === 'dark') return legacy;
    } catch { /* storage restricted */ }
    return null;
}

let preference = storedManual() || 'system';
let resolved = preference === 'system' ? systemTheme() : preference;

function apply() {
    document.documentElement.setAttribute('data-theme', resolved);
    document.querySelector('.portal')?.setAttribute('data-theme', resolved);
    for (const listener of listeners) listener(getTheme());
}

export function getTheme() { return { preference, resolved }; }
export function onThemeChange(listener) { listeners.add(listener); return () => listeners.delete(listener); }

export function setTheme(next) {
    preference = next;
    resolved = next;
    try { localStorage.setItem(KEY, next); localStorage.setItem(LEGACY, next); } catch { /* storage restricted */ }
    apply();
}
export function toggleTheme() { setTheme(resolved === 'dark' ? 'light' : 'dark'); }
export function resetToSystem() {
    preference = 'system';
    resolved = systemTheme();
    try { localStorage.removeItem(KEY); localStorage.removeItem(LEGACY); } catch { /* storage restricted */ }
    apply();
}

media?.addEventListener?.('change', () => {
    if (preference === 'system') { resolved = systemTheme(); apply(); }
});
apply();
