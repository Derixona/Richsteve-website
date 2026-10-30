import {
    createContext,
    useContext,
    useEffect,
    useState,
    type ReactNode
} from 'react';

export type Theme = 'light' | 'dark';
export type ThemePreference = 'system' | 'light' | 'dark';

export interface ThemeContextValue {
    theme: Theme;
    resolvedTheme: Theme;
    themePreference: ThemePreference;
    setTheme: (theme: Theme) => void;
    setThemePreference: (pref: ThemePreference) => void;
    toggleTheme: () => void;
    resetToSystem: () => void;
}

export const THEME_STORAGE_KEY = 'rccu-theme-preference';
export const LEGACY_STORAGE_KEY = 'rccu-dashboard-theme';

/**
 * Returns a user-specific storage key when an authenticated identity exists.
 * Retained for backward-compatibility.
 */
export function getUserThemeKey(): string {
    return THEME_STORAGE_KEY;
}

/**
 * Backward-compatible helper returning the stored theme or resolved theme.
 */
export function getStoredTheme(): Theme {
    const manual = getStoredManualPreference();
    return manual || getSystemTheme();
}

/**
 * Backward-compatible helper persisting the theme.
 */
export function saveTheme(theme: Theme): void {
    if (typeof window === 'undefined') return;
    try {
        localStorage.setItem(THEME_STORAGE_KEY, theme);
        localStorage.setItem(LEGACY_STORAGE_KEY, theme);
        document.documentElement.setAttribute('data-theme', theme);
    } catch { }
}

export const ThemeContext = createContext<ThemeContextValue>({
    theme: 'light',
    resolvedTheme: 'light',
    themePreference: 'system',
    setTheme: () => { },
    setThemePreference: () => { },
    toggleTheme: () => { },
    resetToSystem: () => { },
});

/**
 * Detects whether the host operating system / browser currently prefers dark mode.
 */
export function getSystemTheme(): Theme {
    if (typeof window === 'undefined' || !window.matchMedia) {
        return 'light';
    }
    try {
        return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
    } catch {
        return 'light';
    }
}

/**
 * Reads manual preference from localStorage.
 * Returns null if no explicit preference is set, indicating 'system' mode.
 */
export function getStoredManualPreference(): Theme | null {
    if (typeof window === 'undefined') return null;
    try {
        const pref = localStorage.getItem(THEME_STORAGE_KEY);
        if (pref === 'light' || pref === 'dark') {
            return pref;
        }
        const legacy = localStorage.getItem(LEGACY_STORAGE_KEY);
        if (legacy === 'light' || legacy === 'dark') {
            return legacy;
        }
    } catch {
        // Storage restricted
    }
    return null;
}

/**
 * Resolves initial theme and preference state.
 */
export function getInitialThemeState(): { preference: ThemePreference; resolved: Theme } {
    const manual = getStoredManualPreference();
    if (manual) {
        return { preference: manual, resolved: manual };
    }
    return { preference: 'system', resolved: getSystemTheme() };
}

/**
 * Immediate anti-flash initialization: sets data-theme on document.documentElement
 * as early as module load.
 */
if (typeof document !== 'undefined') {
    const { resolved } = getInitialThemeState();
    document.documentElement.setAttribute('data-theme', resolved);
}

export function ThemeProvider({ children }: { children: ReactNode }) {
    const [themePreference, setThemePreferenceState] = useState<ThemePreference>(() => {
        const manual = getStoredManualPreference();
        return manual ? manual : 'system';
    });

    const [resolvedTheme, setResolvedTheme] = useState<Theme>(() => {
        const manual = getStoredManualPreference();
        return manual ? manual : getSystemTheme();
    });

    // Real-time listener for OS/device prefers-color-scheme changes when in system mode
    useEffect(() => {
        if (typeof window === 'undefined' || !window.matchMedia) return;

        const mediaQuery = window.matchMedia('(prefers-color-scheme: dark)');
        const handleChange = (e: MediaQueryListEvent) => {
            if (themePreference === 'system') {
                const newSystem = e.matches ? 'dark' : 'light';
                setResolvedTheme(newSystem);
            }
        };

        if (mediaQuery.addEventListener) {
            mediaQuery.addEventListener('change', handleChange);
        } else if ((mediaQuery as any).addListener) {
            (mediaQuery as any).addListener(handleChange);
        }

        return () => {
            if (mediaQuery.removeEventListener) {
                mediaQuery.removeEventListener('change', handleChange);
            } else if ((mediaQuery as any).removeListener) {
                (mediaQuery as any).removeListener(handleChange);
            }
        };
    }, [themePreference]);

    // Keep DOM root attribute synchronized immediately whenever resolvedTheme updates
    useEffect(() => {
        if (typeof document !== 'undefined') {
            document.documentElement.setAttribute('data-theme', resolvedTheme);
        }
    }, [resolvedTheme]);

    // Sets an explicit manual theme ('light' or 'dark')
    const setTheme = (nextTheme: Theme) => {
        setThemePreferenceState(nextTheme);
        setResolvedTheme(nextTheme);
        try {
            localStorage.setItem(THEME_STORAGE_KEY, nextTheme);
            localStorage.setItem(LEGACY_STORAGE_KEY, nextTheme);
        } catch { }
    };

    const setThemePreference = (pref: ThemePreference) => {
        if (pref === 'system') {
            resetToSystem();
        } else {
            setTheme(pref);
        }
    };

    // One-click toggle between light and dark
    const toggleTheme = () => {
        const next: Theme = resolvedTheme === 'dark' ? 'light' : 'dark';
        setTheme(next);
    };

    // Restores automatic device theme detection (clears overrides)
    const resetToSystem = () => {
        setThemePreferenceState('system');
        const systemTheme = getSystemTheme();
        setResolvedTheme(systemTheme);
        try {
            localStorage.removeItem(THEME_STORAGE_KEY);
            localStorage.removeItem(LEGACY_STORAGE_KEY);
        } catch { }
    };

    return (
        <ThemeContext.Provider
            value={{
                theme: resolvedTheme,
                resolvedTheme,
                themePreference,
                setTheme,
                setThemePreference,
                toggleTheme,
                resetToSystem,
            }}
        >
            {children}
        </ThemeContext.Provider>
    );
}

export function useTheme(): ThemeContextValue {
    return useContext(ThemeContext);
}

export function SunIcon({ size = 20 }: { size?: number }) {
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden="true"
        >
            <circle cx="12" cy="12" r="5" />
            <line x1="12" y1="1" x2="12" y2="3" />
            <line x1="12" y1="21" x2="12" y2="23" />
            <line x1="4.22" y1="4.22" x2="5.64" y2="5.64" />
            <line x1="18.36" y1="18.36" x2="19.78" y2="19.78" />
            <line x1="1" y1="12" x2="3" y2="12" />
            <line x1="21" y1="12" x2="23" y2="12" />
            <line x1="4.22" y1="19.78" x2="5.64" y2="18.36" />
            <line x1="18.36" y1="5.64" x2="19.78" y2="4.22" />
        </svg>
    );
}

export function MoonIcon({ size = 20 }: { size?: number }) {
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden="true"
        >
            <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
        </svg>
    );
}

/**
 * Universal One-Click Theme Toggle Button.
 * Strictly NO dropdown, NO select, NO popup menu.
 * - Light mode: Displays a Moon icon. Clicking activates Dark mode.
 * - Dark mode: Displays a Sun icon. Clicking activates Light mode.
 */
export function ThemeToggle() {
    const { resolvedTheme, toggleTheme } = useTheme();
    const isDark = resolvedTheme === 'dark';
    const label = isDark ? 'Switch to light mode' : 'Switch to dark mode';

    return (
        <button
            type="button"
            className="appearance-toggle-btn"
            onClick={toggleTheme}
            aria-label={label}
            title={label}
        >
            {isDark ? <SunIcon size={20} /> : <MoonIcon size={20} />}
        </button>
    );
}

/**
 * Settings view panel action allowing users to restore automatic device theme detection.
 */
export function AppearanceSettings() {
    const { themePreference, resolvedTheme, resetToSystem } = useTheme();
    const isSystem = themePreference === 'system';

    return (
        <div className="appearance-settings-block">
            <p>
                <strong>Current appearance:</strong>{' '}
                {resolvedTheme === 'dark' ? 'Dark Mode' : 'Light Mode'}{' '}
                {isSystem ? '(Following device appearance)' : '(Manual preference)'}
            </p>
            {!isSystem && (
                <button
                    type="button"
                    className="button secondary"
                    onClick={resetToSystem}
                >
                    Use device appearance
                </button>
            )}
            {isSystem && (
                <p className="hint-text">
                    <small>Your theme automatically syncs with your device settings.</small>
                </p>
            )}
        </div>
    );
}
