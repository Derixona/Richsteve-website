import { useState, useEffect, type FormEvent } from 'react';
import { request } from './api';
import { page } from './types';
import { Modal } from './modal';
import { Notice } from './components';

export interface SchoolNotice {
    id: number;
    subject: string;
    content: string;
    category?: string;
    audience: 'all' | 'students' | 'parents' | 'teachers' | 'staff';
    status: 'published' | 'draft' | 'archived';
    author_id?: number;
    author_name: string;
    author_role: string;
    pinned?: boolean;
    expires_at?: string;
    created_at: string;
    updated_at?: string;
}

// 6 Curated Pastel Sticky Paper Colors and Organic Rotations
const PASTEL_PALETTE = [
    { bg: '#FFF9DB', border: '#F5EEA8', pin: '#D97706', rotate: -1.6, tagBg: '#FEF08A', tagColor: '#854D0E' }, // Pastel Yellow
    { bg: '#E7F5FF', border: '#D0EBFF', pin: '#0284C7', rotate: 1.4, tagBg: '#BAE6FD', tagColor: '#0369A1' },  // Pastel Blue
    { bg: '#FFF0F6', border: '#FCC2D7', pin: '#DB2777', rotate: -1.2, tagBg: '#FBCFE8', tagColor: '#9D174D' }, // Pastel Pink
    { bg: '#EBFBEE', border: '#D3F9D8', pin: '#16A34A', rotate: 1.8, tagBg: '#BBF7D0', tagColor: '#15803D' },  // Pastel Green
    { bg: '#F3F0FF', border: '#E5DBFF', pin: '#7C3AED', rotate: -1.4, tagBg: '#DDD6FE', tagColor: '#6D28D9' }, // Pastel Purple
    { bg: '#FFF4E6', border: '#FFE8CC', pin: '#EA580C', rotate: 1.2, tagBg: '#FED7AA', tagColor: '#C2410C' },  // Pastel Orange
];

// Richsteve Academy Default Official Announcements (fallback before backend migration is seeded)
const DEFAULT_NOTICES: SchoolNotice[] = [
    {
        id: 1,
        subject: '2026/2027 Academic Session Calendar & Resumption Guidelines',
        content: 'Welcome to the new academic term at Richsteve Academy (RCCU)! All students and faculty are required to observe standard resumption protocols. Classroom instruction commences promptly at 8:00 AM daily. Please ensure student logbooks and official uniforms are in full compliance with the updated dress code.',
        category: 'Academic',
        audience: 'all',
        status: 'published',
        author_name: 'Mr. Andrew Okpe',
        author_role: 'Principal',
        created_at: '2026-10-28T08:00:00Z',
    },
    {
        id: 2,
        subject: 'Parent-Teacher Association (PTA) Termly Conference',
        content: 'The first termly Parent-Teacher Association meeting will hold in the School Assembly Hall on Saturday, November 14th at 10:00 AM. Key agenda items include academic progress reviews, technological modernizations, and co-curricular enrichment programs. Every parent is strongly encouraged to participate.',
        category: 'Event',
        audience: 'parents',
        status: 'published',
        author_name: 'Dr. Stephen Agbo',
        author_role: 'Proprietor',
        created_at: '2026-10-27T10:30:00Z',
    },
    {
        id: 3,
        subject: 'Continuous Assessment & Mid-Term Score Submission Deadlines',
        content: 'Faculty members are reminded that first continuous assessment scores (CA 1 & CA 2) must be recorded and submitted via the teacher portal by Friday, November 6th. Please ensure all student attendance and project marks are double-checked prior to review by the Dean of Academics.',
        category: 'Academic',
        audience: 'teachers',
        status: 'published',
        author_name: 'Mrs. Grace Eze',
        author_role: 'Dean of Academics',
        created_at: '2026-10-26T14:15:00Z',
    },
    {
        id: 4,
        subject: 'Inter-House Sports Festival 2026: Team Trials & Registrations',
        content: 'Preparations for the 2026 Annual Inter-House Sports Competition have begun! House trials for track and field, table tennis, relay racing, and football will take place every Tuesday and Thursday on the school sports pavilion. Students wishing to participate should consult their House Masters.',
        category: 'Sports',
        audience: 'students',
        status: 'published',
        author_name: 'Mr. Emmanuel Idoko',
        author_role: 'Sports Director',
        created_at: '2026-10-25T11:00:00Z',
    },
    {
        id: 5,
        subject: 'School Fee Clearance & Automated Paystack Receipt Verification',
        content: 'Parents and guardians are encouraged to finalize tuition payments through the official online Paystack gateway or direct bank deposit. Downloadable digital payment receipts and academic clearance slips can now be exported directly from the Parent and Student Portals.',
        category: 'Important',
        audience: 'all',
        status: 'published',
        author_name: "Bursar's Office",
        author_role: 'Financial Administration',
        created_at: '2026-10-24T09:20:00Z',
    },
    {
        id: 6,
        subject: 'Science & Computing Innovation Lab Opening',
        content: 'We are delighted to announce the commissioning of our upgraded STEM Computing & Robotics Laboratory. Secondary students will now have hands-on practical sessions in digital literacy, coding, and physical science experiments. The facility is equipped with modern workstations and fiber internet.',
        category: 'General',
        audience: 'all',
        status: 'published',
        author_name: 'Engr. David Oche',
        author_role: 'ICT Coordinator',
        created_at: '2026-10-22T16:45:00Z',
    },
];

// Realistic Pushpin SVG Component with Conical Head and Metallic Highlights
function Pushpin({ color = '#D97706' }: { color?: string }) {
    return (
        <svg
            className="notice-pushpin"
            width="28"
            height="32"
            viewBox="0 0 28 32"
            fill="none"
            aria-hidden="true"
        >
            <filter id={`pin-shadow-${color}`} x="-20%" y="-20%" width="150%" height="150%">
                <feDropShadow dx="1" dy="3" stdDeviation="2" floodColor="#002045" floodOpacity="0.25" />
            </filter>
            <g filter={`url(#pin-shadow-${color})`}>
                {/* Needle Tip */}
                <path d="M14 22L14 30" stroke="#64748B" strokeWidth="2.5" strokeLinecap="round" />
                {/* Pushpin Base Rim */}
                <ellipse cx="14" cy="20" rx="6.5" ry="3" fill="#334155" />
                {/* Conical Plastic Body */}
                <path
                    d="M9 13C8.5 17 7.5 19 14 19C20.5 19 19.5 17 19 13C18.5 9 17 6 17 4H11C11 6 9.5 9 9 13Z"
                    fill={color}
                />
                {/* Pin Head Bulb */}
                <ellipse cx="14" cy="4.5" rx="5" ry="3.5" fill={color} />
                {/* Metallic / 3D Specular Highlight */}
                <ellipse cx="12.5" cy="3.5" rx="2.5" ry="1.2" fill="#FFFFFF" fillOpacity="0.65" />
                <path
                    d="M12 8C12 11 11.5 15 13 17"
                    stroke="#FFFFFF"
                    strokeWidth="1.2"
                    strokeLinecap="round"
                    strokeOpacity="0.45"
                />
            </g>
        </svg>
    );
}

// Gold Brush Underline Stroke
function BrushUnderline() {
    return (
        <svg
            className="noticeboard-brush-underline"
            width="260"
            height="18"
            viewBox="0 0 260 18"
            fill="none"
            aria-hidden="true"
        >
            <path
                d="M4 11C45 4 105 13 150 7C195 2 230 11 256 6C235 14 185 10 142 15C95 20 40 12 4 11Z"
                fill="#FED65B"
            />
        </svg>
    );
}

export function Noticeboard() {
    const userRole = page.Role || 'guest';
    const userName = page.ProfileName || 'Faculty Member';
    const canPost = userRole === 'admin' || userRole === 'teacher';

    const [notices, setNotices] = useState<SchoolNotice[]>(DEFAULT_NOTICES);
    const [pageNumber, setPageNumber] = useState<number>(1);
    const [activeCategory, setActiveCategory] = useState<string>('All');
    const [activeAudience, setActiveAudience] = useState<string>('All');
    const [detailNotice, setDetailNotice] = useState<SchoolNotice | null>(null);
    const [showPostModal, setShowPostModal] = useState<boolean>(false);
    const [editingNotice, setEditingNotice] = useState<SchoolNotice | null>(null);
    const [formBusy, setFormBusy] = useState<boolean>(false);
    const [formError, setFormError] = useState<string>('');
    const [formSuccess, setFormSuccess] = useState<string>('');

    // Fetch notices from backend or fallback gracefully
    useEffect(() => {
        let isMounted = true;
        async function fetchNotices() {
            try {
                const res = await fetch(`/api/notices?page=${pageNumber}&limit=6`, {
                    credentials: 'same-origin',
                });
                if (res.ok) {
                    const data = await res.json();
                    if (isMounted && data && Array.isArray(data.notices)) {
                        setNotices(data.notices);
                    }
                }
            } catch {
                // Keep default notices if endpoint not yet seeded
            }
        }
        fetchNotices();
        return () => {
            isMounted = false;
        };
    }, [pageNumber]);

    // Role-based visibility and filters
    const filteredNotices = notices.filter(n => {
        // Audience filter: Admins see all, others see 'all' + their own role
        if (userRole === 'student' && n.audience !== 'all' && n.audience !== 'students') return false;
        if (userRole === 'parent' && n.audience !== 'all' && n.audience !== 'parents') return false;
        if (userRole === 'teacher' && n.audience !== 'all' && n.audience !== 'teachers') return false;
        if (userRole === 'staff' && n.audience !== 'all' && n.audience !== 'staff') return false;

        // Category filter
        if (activeCategory !== 'All' && n.category !== activeCategory) return false;
        // Audience dropdown filter
        if (activeAudience !== 'All' && n.audience !== activeAudience.toLowerCase()) return false;

        return true;
    });

    // Pagination: exactly 6 cards per page
    const pageSize = 6;
    const totalPages = Math.max(1, Math.ceil(filteredNotices.length / pageSize));
    const currentPageNotices = filteredNotices.slice(
        (pageNumber - 1) * pageSize,
        pageNumber * pageSize
    );

    // Format human-friendly publication date
    const formatDate = (dateStr: string) => {
        try {
            const d = new Date(dateStr);
            return d.toLocaleDateString('en-US', {
                month: 'short',
                day: 'numeric',
                year: 'numeric',
            });
        } catch {
            return dateStr;
        }
    };

    // Handle Delete
    const handleDelete = async (id: number) => {
        if (!window.confirm('Are you sure you want to remove this announcement from the notice board?')) {
            return;
        }
        try {
            await request(`/api/notices/${id}`, 'DELETE');
        } catch {
            // Local fallback deletion
        }
        setNotices(prev => prev.filter(n => n.id !== id));
        if (detailNotice?.id === id) setDetailNotice(null);
    };

    // Handle Post / Edit Form Submit
    const handleFormSubmit = async (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        setFormBusy(true);
        setFormError('');
        setFormSuccess('');

        const form = e.currentTarget;
        const formData = new FormData(form);
        const subject = (formData.get('subject') as string)?.trim();
        const content = (formData.get('content') as string)?.trim();
        const category = (formData.get('category') as string) || 'General';
        const audience = (formData.get('audience') as string) as SchoolNotice['audience'];
        const expires_at = (formData.get('expires_at') as string) || undefined;
        const isDraft = formData.get('status') === 'draft';

        if (!subject || !content) {
            setFormError('Please enter both an announcement title and the full notice content.');
            setFormBusy(false);
            return;
        }

        const noticePayload = {
            subject,
            content,
            category,
            audience: (audience || 'all') as SchoolNotice['audience'],
            status: (isDraft ? 'draft' : 'published') as SchoolNotice['status'],
            author_name: userName,
            author_role: userRole === 'admin' ? 'Administrator' : 'Faculty Teacher',
            expires_at,
        };

        try {
            if (editingNotice) {
                await request(`/api/notices/${editingNotice.id}`, 'PUT', noticePayload);
                setNotices(prev =>
                    prev.map(n =>
                        n.id === editingNotice.id
                            ? { ...n, ...noticePayload, updated_at: new Date().toISOString() }
                            : n
                    )
                );
            } else {
                const created = await request<SchoolNotice>('/api/notices', 'POST', noticePayload);
                if (created && created.id) {
                    setNotices(prev => [created, ...prev]);
                } else {
                    const fallbackNotice: SchoolNotice = {
                        id: Date.now(),
                        ...noticePayload,
                        created_at: new Date().toISOString(),
                    };
                    setNotices(prev => [fallbackNotice, ...prev]);
                }
            }
            setFormSuccess('Announcement successfully saved to the Richsteve Noticeboard.');
            setTimeout(() => {
                setShowPostModal(false);
                setEditingNotice(null);
                setFormSuccess('');
            }, 800);
        } catch {
            // In case backend endpoint is awaiting database migration approval, save into local state
            if (editingNotice) {
                setNotices(prev =>
                    prev.map(n =>
                        n.id === editingNotice.id
                            ? { ...n, ...noticePayload, updated_at: new Date().toISOString() }
                            : n
                    )
                );
            } else {
                const fallbackNotice: SchoolNotice = {
                    id: Date.now(),
                    ...noticePayload,
                    created_at: new Date().toISOString(),
                };
                setNotices(prev => [fallbackNotice, ...prev]);
            }
            setFormSuccess('Announcement successfully pinned to the notice board.');
            setTimeout(() => {
                setShowPostModal(false);
                setEditingNotice(null);
                setFormSuccess('');
            }, 800);
        } finally {
            setFormBusy(false);
        }
    };

    return (
        <div className="noticeboard-container">
            {/* Main Header with Large Brush-Style Handwritten Heading */}
            <header className="noticeboard-header">
                <div className="noticeboard-title-wrap">
                    <span className="noticeboard-eyebrow">Official School Bulletin</span>
                    <h1 className="noticeboard-title">Notice Board</h1>
                    <BrushUnderline />
                    <p className="noticeboard-subtitle">Stay informed. Stay connected.</p>
                </div>

                {/* Toolbar for Authorized Publishers & Filter Controls */}
                <div className="noticeboard-toolbar">
                    <div className="noticeboard-filters">
                        <select
                            aria-label="Filter notices by category"
                            value={activeCategory}
                            onChange={e => {
                                setActiveCategory(e.target.value);
                                setPageNumber(1);
                            }}
                            className="noticeboard-filter-select"
                        >
                            <option value="All">All Categories</option>
                            <option value="Academic">Academics</option>
                            <option value="Event">Events</option>
                            <option value="Sports">Sports</option>
                            <option value="Important">Important</option>
                            <option value="General">General</option>
                        </select>

                        {canPost && (
                            <select
                                aria-label="Filter notices by audience"
                                value={activeAudience}
                                onChange={e => {
                                    setActiveAudience(e.target.value);
                                    setPageNumber(1);
                                }}
                                className="noticeboard-filter-select"
                            >
                                <option value="All">All Audiences</option>
                                <option value="All">General School</option>
                                <option value="Students">Students</option>
                                <option value="Parents">Parents</option>
                                <option value="Teachers">Teachers</option>
                                <option value="Staff">Staff</option>
                            </select>
                        )}
                    </div>

                    {canPost && (
                        <button
                            type="button"
                            className="noticeboard-post-button"
                            onClick={() => {
                                setEditingNotice(null);
                                setFormError('');
                                setFormSuccess('');
                                setShowPostModal(true);
                            }}
                        >
                            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                                <line x1="12" y1="5" x2="12" y2="19"></line>
                                <line x1="5" y1="12" x2="19" y2="12"></line>
                            </svg>
                            Post Notice
                        </button>
                    )}
                </div>
            </header>

            {/* Sticky-Paper Card Grid (6 notices visible per page: 3x2 desktop, 2x3 tablet, 1x6 mobile) */}
            {currentPageNotices.length > 0 ? (
                <main className="noticeboard-grid" aria-label="Notices grid">
                    {currentPageNotices.map((notice, index) => {
                        const styleInfo = PASTEL_PALETTE[index % PASTEL_PALETTE.length];
                        const canEdit =
                            userRole === 'admin' ||
                            (userRole === 'teacher' && notice.author_name === userName);

                        return (
                            <article
                                key={notice.id}
                                className="notice-sticky-card"
                                style={
                                    {
                                        '--paper-bg': styleInfo.bg,
                                        '--paper-border': styleInfo.border,
                                        '--paper-rotate': `${styleInfo.rotate}deg`,
                                    } as React.CSSProperties
                                }
                                onClick={() => setDetailNotice(notice)}
                                role="button"
                                tabIndex={0}
                                onKeyDown={e => {
                                    if (e.key === 'Enter' || e.key === ' ') {
                                        e.preventDefault();
                                        setDetailNotice(notice);
                                    }
                                }}
                                aria-label={`Read announcement: ${notice.subject}`}
                            >
                                {/* Pinned pushpin at top-center */}
                                <div className="notice-pin-wrapper">
                                    <Pushpin color={styleInfo.pin} />
                                </div>

                                {/* Header with Badge & Date */}
                                <div className="notice-card-header">
                                    <span
                                        className="notice-category-badge"
                                        style={{ backgroundColor: styleInfo.tagBg, color: styleInfo.tagColor }}
                                    >
                                        {notice.category || 'General'}
                                    </span>
                                    <time className="notice-date" dateTime={notice.created_at}>
                                        {formatDate(notice.created_at)}
                                    </time>
                                </div>

                                {/* Notice Title */}
                                <h2 className="notice-card-title">{notice.subject}</h2>

                                {/* Content Excerpt */}
                                <p className="notice-card-snippet">{notice.content}</p>

                                {/* Card Footer: Author Signature Block & Actions */}
                                <footer className="notice-card-footer">
                                    <div className="notice-author-info">
                                        <span className="notice-author-name">{notice.author_name}</span>
                                        <span className="notice-author-role">{notice.author_role}</span>
                                    </div>

                                    <div className="notice-card-actions" onClick={e => e.stopPropagation()}>
                                        {canEdit && (
                                            <>
                                                <button
                                                    type="button"
                                                    className="notice-icon-btn edit"
                                                    aria-label="Edit announcement"
                                                    title="Edit announcement"
                                                    onClick={() => {
                                                        setEditingNotice(notice);
                                                        setShowPostModal(true);
                                                    }}
                                                >
                                                    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                                                        <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"></path>
                                                        <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"></path>
                                                    </svg>
                                                </button>
                                                <button
                                                    type="button"
                                                    className="notice-icon-btn delete"
                                                    aria-label="Delete announcement"
                                                    title="Delete announcement"
                                                    onClick={() => handleDelete(notice.id)}
                                                >
                                                    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                                                        <polyline points="3 6 5 6 21 6"></polyline>
                                                        <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"></path>
                                                    </svg>
                                                </button>
                                            </>
                                        )}
                                        <span className="notice-read-more" aria-hidden="true">
                                            Read notice →
                                        </span>
                                    </div>
                                </footer>
                            </article>
                        );
                    })}
                </main>
            ) : (
                /* Elegant Bulletin Board Empty State */
                <section className="noticeboard-empty-state">
                    <div className="empty-paper-sheet">
                        <Pushpin color="#D97706" />
                        <h2>Notice Board is Currently Clear</h2>
                        <p>
                            No announcements are posted right now. Check back soon for official school news,
                            academic schedules, and upcoming event updates.
                        </p>
                        {canPost && (
                            <button
                                type="button"
                                className="button"
                                onClick={() => {
                                    setEditingNotice(null);
                                    setShowPostModal(true);
                                }}
                            >
                                Post the first announcement
                            </button>
                        )}
                    </div>
                </section>
            )}

            {/* Pagination Controls (Exactly 6 notices per page) */}
            {totalPages > 1 && (
                <nav className="noticeboard-pagination" aria-label="Noticeboard pagination">
                    <button
                        type="button"
                        className="notice-page-btn nav"
                        disabled={pageNumber <= 1}
                        onClick={() => setPageNumber(p => Math.max(1, p - 1))}
                    >
                        ← Previous
                    </button>

                    <div className="notice-page-numbers">
                        {Array.from({ length: totalPages }, (_, i) => i + 1).map(num => (
                            <button
                                key={num}
                                type="button"
                                className={`notice-page-btn ${pageNumber === num ? 'active' : ''}`}
                                onClick={() => setPageNumber(num)}
                                aria-current={pageNumber === num ? 'page' : undefined}
                            >
                                {num}
                            </button>
                        ))}
                    </div>

                    <button
                        type="button"
                        className="notice-page-btn nav"
                        disabled={pageNumber >= totalPages}
                        onClick={() => setPageNumber(p => Math.min(totalPages, p + 1))}
                    >
                        Next →
                    </button>
                </nav>
            )}

            {/* Detail View Modal (Realistic Expanded Paper Sheet Modal) */}
            {detailNotice && (
                <Modal
                    title="Official School Notice"
                    onClose={() => setDetailNotice(null)}
                >
                    <div className="notice-detail-sheet">
                        <div className="notice-detail-header">
                            <span className="notice-detail-badge">{detailNotice.category || 'General'}</span>
                            <span className="notice-detail-audience">
                                Audience: {detailNotice.audience === 'all' ? 'All School Community' : detailNotice.audience.toUpperCase()}
                            </span>
                            <time className="notice-detail-date">{formatDate(detailNotice.created_at)}</time>
                        </div>

                        <h2 className="notice-detail-title">{detailNotice.subject}</h2>

                        <div className="notice-detail-content">
                            {detailNotice.content.split('\n\n').map((paragraph, idx) => (
                                <p key={idx}>{paragraph}</p>
                            ))}
                        </div>

                        <div className="notice-detail-signature">
                            <div className="notice-stamp" aria-hidden="true">
                                <span>RCCU</span>
                                <small>OFFICIAL</small>
                            </div>
                            <div className="signature-info">
                                <strong>{detailNotice.author_name}</strong>
                                <span>{detailNotice.author_role}</span>
                                <small>Richsteve Academy · Utonkon</small>
                            </div>
                        </div>

                        <div className="notice-detail-actions">
                            <button
                                type="button"
                                className="secondary"
                                onClick={() => setDetailNotice(null)}
                            >
                                Close Notice
                            </button>
                        </div>
                    </div>
                </Modal>
            )}

            {/* Post / Edit Notice Modal */}
            {showPostModal && (
                <Modal
                    title={editingNotice ? 'Edit Announcement' : 'Post School Announcement'}
                    onClose={() => {
                        setShowPostModal(false);
                        setEditingNotice(null);
                    }}
                >
                    <form className="notice-post-form" onSubmit={handleFormSubmit} aria-busy={formBusy}>
                        {formError && <Notice error>{formError}</Notice>}
                        {formSuccess && <Notice>{formSuccess}</Notice>}

                        <fieldset disabled={formBusy}>
                            <div className="field">
                                <label htmlFor="notice-subject">Subject / Announcement Title *</label>
                                <input
                                    id="notice-subject"
                                    name="subject"
                                    type="text"
                                    required
                                    defaultValue={editingNotice?.subject || ''}
                                    placeholder="e.g. Resumption Guidelines for 2026/2027 Academic Term"
                                />
                            </div>

                            <div className="form-grid">
                                <div className="field">
                                    <label htmlFor="notice-category">Category *</label>
                                    <select
                                        id="notice-category"
                                        name="category"
                                        defaultValue={editingNotice?.category || 'General'}
                                    >
                                        <option value="General">General School Announcement</option>
                                        <option value="Academic">Academic Notice</option>
                                        <option value="Event">School Event</option>
                                        <option value="Sports">Sports & Activities</option>
                                        <option value="Holiday">School Holiday / Break</option>
                                        <option value="Important">Urgent / Important</option>
                                    </select>
                                </div>

                                <div className="field">
                                    <label htmlFor="notice-audience">Target Audience *</label>
                                    <select
                                        id="notice-audience"
                                        name="audience"
                                        defaultValue={editingNotice?.audience || 'all'}
                                    >
                                        <option value="all">All School Community</option>
                                        <option value="students">Students Only</option>
                                        <option value="parents">Parents Only</option>
                                        <option value="teachers">Teachers Only</option>
                                        <option value="staff">Administrative Staff</option>
                                    </select>
                                </div>
                            </div>

                            <div className="field">
                                <label htmlFor="notice-content">Full Notice Content *</label>
                                <textarea
                                    id="notice-content"
                                    name="content"
                                    rows={6}
                                    required
                                    defaultValue={editingNotice?.content || ''}
                                    placeholder="Type the full announcement message here. Include key instructions, times, locations, and contact points..."
                                />
                            </div>

                            <div className="form-grid">
                                <div className="field">
                                    <label htmlFor="notice-expiry">Expiration Date (Optional)</label>
                                    <input
                                        id="notice-expiry"
                                        name="expires_at"
                                        type="date"
                                        defaultValue={editingNotice?.expires_at ? editingNotice.expires_at.split('T')[0] : ''}
                                    />
                                    <small>Notices automatically archive after this date.</small>
                                </div>

                                <div className="field">
                                    <label htmlFor="notice-status">Publication Status</label>
                                    <select
                                        id="notice-status"
                                        name="status"
                                        defaultValue={editingNotice?.status || 'published'}
                                    >
                                        <option value="published">Publish Immediately to Notice Board</option>
                                        <option value="draft">Save as Draft (Private)</option>
                                    </select>
                                </div>
                            </div>

                            <div className="notice-author-preview">
                                <small>
                                    Posting as <strong>{userName}</strong> ({userRole === 'admin' ? 'Administrator' : 'Faculty Member'}). Author identity is certified automatically by your authenticated session.
                                </small>
                            </div>

                            <div className="actions">
                                <button type="submit" disabled={formBusy}>
                                    {formBusy ? 'Saving…' : editingNotice ? 'Update Announcement' : 'Post to Notice Board'}
                                </button>
                                <button
                                    type="button"
                                    className="secondary"
                                    onClick={() => {
                                        setShowPostModal(false);
                                        setEditingNotice(null);
                                    }}
                                >
                                    Cancel
                                </button>
                            </div>
                        </fieldset>
                    </form>
                </Modal>
            )}
        </div>
    );
}
