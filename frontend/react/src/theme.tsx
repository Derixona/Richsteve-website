import {
    createContext,
    useContext,
    useEffect,
    useRef,
    useState,
    type ReactNode,
    type KeyboardEvent as ReactKeyboardEvent
} from 'react';
import { page } from './types';

export type Theme = 'light' | 'dark';

export interface ThemeContextValue {
    theme: Theme;
    setTheme: (theme: Theme) => void;
    toggleTheme: () => void;
}

export const ThemeContext = createContext<ThemeContextValue>({
    theme: 'light',
    setTheme: () => {},
    toggleTheme: () => {},
});

/**
 * Returns a user-specific storage key when an authenticated identity exists.
 * Does not expose sensitive account information (passwords, tokens, emails).
 * Falls back to 'rccu-dashboard-theme'.
 */
export function getUserThemeKey(): string {
    if (typeof window === 'undefined') return 'rccu-dashboard-theme';
    try {
        if (page?.Student?.id) {
            return `rccu-theme-student-${page.Student.id}`;
        }
        if (page?.Teacher?.employee_number) {
            return `rccu-theme-teacher-${page.Teacher.employee_number}`;
        }
        if (page?.Role && page?.ProfileName) {
            const cleanName = page.ProfileName.replace(/[^a-zA-Z0-9_-]/g, '_');
            return `rccu-theme-${page.Role}-${cleanName}`;
        }
    } catch {
        // Fallback safely
    }
    return 'rccu-dashboard-theme';
}

/**
 * Retrieves the stored appearance theme. Checks user-specific preference first,
 * then global fallback, defaulting to 'light'.
 */
export function getStoredTheme(): Theme {
    if (typeof window === 'undefined') return 'light';
    try {
        const userKey = getUserThemeKey();
        const userTheme = localStorage.getItem(userKey);
        if (userTheme === 'light' || userTheme === 'dark') {
            return userTheme;
        }
        const globalTheme = localStorage.getItem('rccu-dashboard-theme');
        if (globalTheme === 'light' || globalTheme === 'dark') {
            return globalTheme;
        }
    } catch {
        // LocalStorage may be blocked or restricted
    }
    return 'light';
}

/**
 * Persists the selected appearance theme to localStorage and updates DOM root attributes.
 */
export function saveTheme(theme: Theme): void {
    if (typeof window === 'undefined') return;
    try {
        const userKey = getUserThemeKey();
        localStorage.setItem(userKey, theme);
        localStorage.setItem('rccu-dashboard-theme', theme);
        document.documentElement.setAttribute('data-theme', theme);
    } catch {
        // Handle localStorage restrictions gracefully
    }
}

/**
 * Immediate anti-flash initialization: sets data-theme on document.documentElement
 * as early as module load.
 */
if (typeof document !== 'undefined') {
    const initial = getStoredTheme();
    document.documentElement.setAttribute('data-theme', initial);
}

export function ThemeProvider({ children }: { children: ReactNode }) {
    const [theme, setThemeState] = useState<Theme>(() => getStoredTheme());

    const setTheme = (nextTheme: Theme) => {
        setThemeState(nextTheme);
        saveTheme(nextTheme);
    };

    const toggleTheme = () => {
        setTheme(theme === 'dark' ? 'light' : 'dark');
    };

    // Keep DOM attribute synchronized immediately
    useEffect(() => {
        document.documentElement.setAttribute('data-theme', theme);
        saveTheme(theme);
    }, [theme]);

    return (
        <ThemeContext.Provider value={{ theme, setTheme, toggleTheme }}>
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
 * Universal Dashboard Appearance Toggle and Compact Menu.
 * Mounts in the top-right section of the dashboard navigation header.
 */
export function ThemeToggle() {
    const { theme, setTheme } = useTheme();
    const [isOpen, setIsOpen] = useState(false);
    const containerRef = useRef<HTMLDivElement>(null);
    const buttonRef = useRef<HTMLButtonElement>(null);
    const menuRef = useRef<HTMLDivElement>(null);

    // Close on outside click
    useEffect(() => {
        if (!isOpen) return;
        const handleClickOutside = (e: MouseEvent) => {
            if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
                setIsOpen(false);
            }
        };
        document.addEventListener('mousedown', handleClickOutside);
        return () => document.removeEventListener('mousedown', handleClickOutside);
    }, [isOpen]);

    // Keyboard navigation (Escape closes, arrow keys navigate)
    const handleMenuKeyDown = (e: ReactKeyboardEvent) => {
        if (e.key === 'Escape') {
            e.preventDefault();
            setIsOpen(false);
            buttonRef.current?.focus();
        } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
            e.preventDefault();
            const buttons = menuRef.current?.querySelectorAll<HTMLButtonElement>('button[role="menuitemradio"]');
            if (!buttons || buttons.length === 0) return;
            const currentFocus = document.activeElement;
            if (e.key === 'ArrowDown') {
                if (currentFocus === buttons[0]) buttons[1]?.focus();
                else buttons[0]?.focus();
            } else {
                if (currentFocus === buttons[1]) buttons[0]?.focus();
                else buttons[1]?.focus();
            }
        }
    };

    return (
        <div className="appearance-menu-container" ref={containerRef}>
            <button
                ref={buttonRef}
                type="button"
                className="appearance-toggle-btn"
                aria-label={`Appearance: currently ${theme === 'dark' ? 'Dark' : 'Light'} Mode. Click to change theme.`}
                aria-haspopup="true"
                aria-expanded={isOpen}
                onClick={() => setIsOpen(prev => !prev)}
                title="Change appearance"
            >
                {theme === 'dark' ? <MoonIcon size={20} /> : <SunIcon size={20} />}
            </button>

            {isOpen && (
                <div
                    ref={menuRef}
                    className="appearance-dropdown"
                    role="menu"
                    aria-label="Appearance options"
                    onKeyDown={handleMenuKeyDown}
                >
                    <div className="appearance-dropdown-title">APPEARANCE</div>
                    <div className="appearance-options">
                        <button
                            type="button"
                            role="menuitemradio"
                            aria-checked={theme === 'light'}
                            className={`appearance-option ${theme === 'light' ? 'selected' : ''}`}
                            onClick={() => {
                                setTheme('light');
                                setIsOpen(false);
                                buttonRef.current?.focus();
                            }}
                        >
                            <span className="appearance-option-icon" aria-hidden="true">
                                <SunIcon size={16} />
                            </span>
                            <span className="appearance-option-label">Light Mode</span>
                            {theme === 'light' && (
                                <span className="appearance-check" aria-hidden="true">✓</span>
                            )}
                        </button>

                        <button
                            type="button"
                            role="menuitemradio"
                            aria-checked={theme === 'dark'}
                            className={`appearance-option ${theme === 'dark' ? 'selected' : ''}`}
                            onClick={() => {
                                setTheme('dark');
                                setIsOpen(false);
                                buttonRef.current?.focus();
                            }}
                        >
                            <span className="appearance-option-icon" aria-hidden="true">
                                <MoonIcon size={16} />
                            </span>
                            <span className="appearance-option-label">Dark Mode</span>
                            {theme === 'dark' && (
                                <span className="appearance-check" aria-hidden="true">✓</span>
                            )}
                        </button>
                    </div>
                </div>
            )}
        </div>
    );
}

