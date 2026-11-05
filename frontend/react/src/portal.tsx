import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { request } from './api';
import { Field, Notice, Photo } from './components';
import { asset, href, page } from './types';
import { ScoreEntry } from './scores';
import { Dashboard } from './dashboards';
import { Results } from './results';
import { Classes, PendingRegistrations, Fees, AcademicSessions } from './office';
import { ResultReview, AttendanceHistory } from './review';
import { AccountRegistration, Directory } from './people';
import { Promotion, Archive } from './lifecycle';
import { MakePayment, PaymentHistory } from './payments';
import { Emails, VisitorFeedback } from './messages';
import { Modal } from './modal';
import { Noticeboard } from './Noticeboard';
import { RoyaltyManager, GalleryManager, NotificationQueue } from './ContentManagers';
import { ThemeProvider, ThemeToggle, AppearanceSettings, useTheme } from './theme';
import { StudentFirstLoginModal } from './StudentFirstLoginModal';
import { StudentAttendancePage } from './StudentAttendancePage';
import {
    TeacherMyClass,
    TeacherAttendance,
    TeacherContinuousAssessment,
    TeacherClassCAReview,
    TeacherResultPreparation,
    TeacherPublishResults,
} from './AcademicManagement';

const menus: Record<string, string[][]> = {
    admin: [
        ['Dashboard', 'dashboard'],
        ['Onboard', 'onboard'],
        ['Students', 'students'],
        ['Pending Registrations', 'pending-students'],
        ['Parents', 'parents'],
        ['Teachers', 'teachers'],
        ['Classes', 'classes'],
        ['Academic Sessions', 'academic-sessions'],
        ['Fee Structures', 'fees'],
        ['Payments', 'payments'],
        ['Attendance History', 'attendance-history'],
        ['Promotion', 'promotion'],
        ['Archived Students', 'graduated-students'],
        ['Emails', 'emails'],
        ['Visitor Feedback', 'feedback'],
        ['Royalty Showcase', 'royalty'],
        ['School Gallery', 'gallery'],
        ['Notification Queue', 'notification-queue'],
        ['Noticeboard', 'noticeboard'],
        ['Settings', 'settings'],
    ],
    staff: [
        ['Dashboard', 'dashboard'],
        ['Pending Registrations', 'pending-students'],
        ['Attendance History', 'attendance-history'],
        ['Classes', 'classes'],
        ['Promotion', 'promotion'],
        ['Archived Students', 'graduated-students'],
        ['Noticeboard', 'noticeboard'],
        ['Settings', 'settings'],
    ],
    teacher: [
        ['Dashboard', 'dashboard'],
        ['My Class', 'dashboard?view=my-class'],
        ['Attendance', 'dashboard?view=attendance'],
        ['Continuous Assessment', 'dashboard?view=ca'],
        ['Class CA Review', 'dashboard?view=ca-review'],
        ['Result Preparation', 'dashboard?view=result-prep'],
        ['Publish Results', 'dashboard?view=publish-results'],
        ['Score Entry', 'score-entry'],
        ['Noticeboard', 'noticeboard'],
        ['Settings', 'settings'],
    ],
    student: [
        ['Dashboard', 'dashboard'],
        ['My Attendance', 'dashboard?view=attendance'],
        ['My Results', 'result'],
        ['Make Payment', 'payment'],
        ['Payment History', 'payment-history'],
        ['Timetable', 'timetable'],
        ['Noticeboard', 'noticeboard'],
        ['Settings', 'settings'],
    ],
    parent: [
        ['Dashboard', 'dashboard'],
        ['My Children', 'children'],
        ['Child Results', 'result'],
        ['School News', 'news'],
        ['Noticeboard', 'noticeboard'],
    ],
};
function Avatar({ src }: {
    src?: string;
}) {
    return <img className="avatar" src={src || asset('default-avatar.svg')} alt="Profile photograph" onError={e => {
            if (e.currentTarget.src.endsWith('default-avatar.svg'))
                return;
            e.currentTarget.src = asset('default-avatar.svg');
        }}/>;
}
function PasswordForm({ onSaved }: {
    onSaved?: () => void;
}) {
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [success, setSuccess] = useState('');
    async function save(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        const form = e.currentTarget;
        const d = new FormData(form);
        setError('');
        setSuccess('');
        if (d.get('new') !== d.get('confirm')) {
            setError('New password and confirmation do not match.');
            return;
        }
        setBusy(true);
        try {
            const office = page.Role === 'admin' || page.Role === 'staff';
            const result = await request<{
                message: string;
            }>(office ? '/admin/password' : '/change-password', 'PUT', office ? { current_password: d.get('current'), new_password: d.get('new'), confirm_password: d.get('confirm') } : { old_password: d.get('current'), new_password: d.get('new') });
            setSuccess(result.message || 'Password updated.');
            form.reset();
            onSaved?.();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <form onSubmit={save} aria-busy={busy}><h2>Password</h2><p>Use your current password to authorize this change.</p>{error && <Notice error>{error}</Notice>}{success && <Notice>{success}</Notice>}<fieldset disabled={busy}><legend className="sr-only">Change password</legend><Field label="Current password *"><input name="current" type="password" required autoComplete="current-password"/></Field><Field label="New password *" hint="At least 8 characters."><input name="new" type="password" minLength={8} required autoComplete="new-password"/></Field><Field label="Confirm new password *"><input name="confirm" type="password" minLength={8} required autoComplete="new-password"/></Field><button type="submit">{busy ? 'Saving…' : 'Update Password'}</button></fieldset></form>;
}
function AvatarForm({ onSaved }: {
    onSaved?: (src: string) => void;
}) {
    const [busy, setBusy] = useState(false), [error, setError] = useState(''), [success, setSuccess] = useState(''), [src, setSrc] = useState(page.ProfileAvatar);
    async function save(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        const form = e.currentTarget;
        const d = new FormData(form);
        const file = d.get('avatar') as File;
        if (!file?.size || !['image/jpeg', 'image/png', 'image/gif'].includes(file.type) || file.size > 5 * 1024 * 1024) {
            setError('Choose a JPEG, PNG or GIF photograph no larger than 5 MB.');
            return;
        }
        setBusy(true);
        setError('');
        setSuccess('');
        try {
            const role = page.Role === 'staff' ? 'admin' : page.Role;
            const result = await request<{
                avatar_path: string;
            }>(`/${role}/avatar`, 'POST', d);
            setSrc(result.avatar_path);
            onSaved?.(result.avatar_path);
            form.reset();
            setSuccess('Profile photograph saved.');
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <form onSubmit={save} aria-busy={busy}><h2>Profile photograph</h2><p>Save independently from your password.</p>{error && <Notice error>{error}</Notice>}{success && <Notice>{success}</Notice>}<Avatar src={src}/><fieldset disabled={busy}><legend className="sr-only">Upload profile photograph</legend><Field label="Choose photo" hint="JPEG, PNG or GIF · maximum 5 MB."><input name="avatar" type="file" accept="image/jpeg,image/png,image/gif" required/></Field><button type="submit">{busy ? 'Uploading…' : 'Upload Avatar'}</button></fieldset></form>;
}
function StudentProfile() {
    const student = page.Student!;
    const [busy, setBusy] = useState(false), [message, setMessage] = useState(''), [error, setError] = useState(false);
    async function save(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy)
            return;
        setBusy(true);
        setMessage('');
        const d = new FormData(e.currentTarget);
        try {
            const result = await request<{
                message: string;
            }>(`/student/${student.id}`, 'PUT', { full_name: d.get('full_name'), phone_number: d.get('phone_number') });
            setError(false);
            setMessage(result.message || 'Profile updated.');
        }
        catch (err) {
            setError(true);
            setMessage((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    return <section className="card"><h2>Profile information</h2><p>{student.reg_number} · {student.class} · {student.email}</p>{message && <Notice error={error}>{message}</Notice>}<form onSubmit={save}><fieldset disabled={busy}><legend className="sr-only">Edit profile</legend><Field label="Full name *"><input name="full_name" defaultValue={student.full_name} required/></Field><Field label="Phone number"><input type="tel" name="phone_number" defaultValue={student.phone_number}/></Field><button type="submit">{busy ? 'Saving…' : 'Save Profile'}</button></fieldset></form></section>;
}
function PortalContent() {
    const { theme } = useTheme();
    const [open, setOpen] = useState(false), [logoutBusy, setLogoutBusy] = useState(false), [error, setError] = useState(''), [avatar, setAvatar] = useState(page.ProfileAvatar), [setup, setSetup] = useState(!!page.NeedsSetup), [needsPassword, setNeedsPassword] = useState(!!page.NeedsPassword), [needsPhoto, setNeedsPhoto] = useState(!!page.NeedsPhoto);
    const prefix = page.Role === 'staff' ? 'admin-staff' : page.Role;
    const toggle = useRef<HTMLButtonElement>(null);
    const sidebar = useRef<HTMLElement>(null);
    const [mobile, setMobile] = useState(() => window.matchMedia('(max-width: 980px)').matches);
    useEffect(() => { const media = window.matchMedia('(max-width: 980px)'); const update = () => setMobile(media.matches); media.addEventListener('change', update); return () => media.removeEventListener('change', update); }, []);
    useEffect(() => { if (open && mobile)
        sidebar.current?.querySelector<HTMLButtonElement>('.drawer-close')?.focus(); }, [open, mobile]);
    useEffect(() => {
        const escape = (e: KeyboardEvent) => {
            if (e.key === 'Escape' && !document.querySelector('dialog[open]')) {
                setOpen(false);
                toggle.current?.focus();
            }
        };
        window.addEventListener('keydown', escape);
        return () => window.removeEventListener('keydown', escape);
    }, []);
    async function logout() {
        if (logoutBusy)
            return;
        setLogoutBusy(true);
        setError('');
        try {
            await request('/logout', 'POST');
            for (const s of [sessionStorage, localStorage]) {
                s.removeItem('token');
                s.removeItem('role');
            }
            window.location.assign('/login');
        }
        catch (err) {
            setError((err as Error).message);
            setLogoutBusy(false);
        }
    }
    const searchParams = typeof window !== 'undefined' ? new URLSearchParams(window.location.search) : new URLSearchParams();
    const currentView = searchParams.get('view') || searchParams.get('tab') || '';
    const cleanPagePath = (page.Path || '').replace(/\/+$/, '') || '/';

    let content: ReactNode;
    if (page.Path === '/student/attendance' || ((page.Path.endsWith('/dashboard') || page.Path === '/student/dashboard') && currentView === 'attendance'))
        content = <StudentAttendancePage />;
    else if (page.Path === '/teacher/my-class' || (page.Path.endsWith('/dashboard') && currentView === 'my-class'))
        content = <TeacherMyClass />;
    else if (page.Path === '/teacher/attendance' || (page.Path.endsWith('/dashboard') && currentView === 'attendance'))
        content = <TeacherAttendance />;
    else if (page.Path === '/teacher/ca' || (page.Path.endsWith('/dashboard') && currentView === 'ca'))
        content = <TeacherContinuousAssessment />;
    else if (page.Path === '/teacher/ca-review' || (page.Path.endsWith('/dashboard') && currentView === 'ca-review'))
        content = <TeacherClassCAReview />;
    else if (page.Path === '/teacher/result-prep' || (page.Path.endsWith('/dashboard') && currentView === 'result-prep'))
        content = <TeacherResultPreparation />;
    else if (page.Path === '/teacher/publish-results' || (page.Path.endsWith('/dashboard') && currentView === 'publish-results'))
        content = <TeacherPublishResults />;
    else if (page.Path.endsWith('/noticeboard') || page.Path === '/parent/news' || ((page.Path.endsWith('/dashboard') || page.Path.endsWith('/settings')) && currentView === 'noticeboard'))
        content = <Noticeboard />;
    else if (page.Path.endsWith('/dashboard') || page.Path === '/parent/children')
        content = <Dashboard />;
    else if (page.Path === '/admin/emails')
        content = <Emails />;
    else if (page.Path === '/admin/feedback')
        content = <VisitorFeedback />;
    else if (cleanPagePath === '/admin/royalty')
        content = <RoyaltyManager />;
    else if (cleanPagePath === '/admin/gallery')
        content = <GalleryManager />;
    else if (cleanPagePath === '/admin/notification-queue')
        content = <NotificationQueue />;
    else if (page.Path.endsWith('/promotion'))
        content = <Promotion />;
    else if (page.Path.endsWith('/graduated-students'))
        content = <Archive />;
    else if (page.Path === '/student/payment')
        content = <MakePayment />;
    else if (page.Path === '/student/payment-history' || page.Path === '/admin/payments')
        content = <PaymentHistory />;
    else if (page.Path === '/admin/onboard' || cleanPagePath === '/admin/onboard' || page.Path === '/admin/registration' || cleanPagePath === '/admin/registration')
        content = <AccountRegistration />;
    else if (page.Path === '/admin/students')
        content = <Directory kind="student"/>;
    else if (page.Path === '/admin/parents')
        content = <Directory kind="parent"/>;
    else if (page.Path === '/admin/teachers' || page.Path === '/admin/attendance')
        content = <Directory kind="teacher"/>;
    else if (page.Path === '/admin/results' || page.Path === '/admin-staff/result-entry')
        content = <ResultReview />;
    else if (page.Path.endsWith('/attendance-history'))
        content = <AttendanceHistory />;
    else if (page.Path.endsWith('/classes'))
        content = <Classes />;
    else if (page.Path.endsWith('/pending-students'))
        content = <PendingRegistrations />;
    else if (page.Path === '/admin/fees')
        content = <Fees />;
    else if (page.Path === '/admin/academic-sessions')
        content = <AcademicSessions />;
    else if (page.Path.endsWith('/result'))
        content = <Results />;
    else if (page.Path.endsWith('/settings') && page.OfficeSettingsAvailable === false)
        content = <Notice>Self-service account settings are not available for this staff account. Contact the school administrator for help with your profile or password.</Notice>;
    else if (page.Path.endsWith('/settings'))
        content = (
            <div className="stack">
                {page.Student && <StudentProfile />}
                <section className="card">
                    <h2>Appearance</h2>
                    <AppearanceSettings />
                </section>
                <section className="card">
                    <AvatarForm onSaved={setAvatar}/>
                </section>
                <section className="card">
                    <PasswordForm />
                </section>
            </div>
        );
    else if (page.Path === '/teacher/score-entry')
        content = <ScoreEntry />;
    else if (page.Path === '/student/timetable')
        content = <section className="card"><h2>Weekly schedule</h2><p>This is the school’s shared timetable. Confirm any updates with the office.</p><a href={asset('timetable.jpg')} target="_blank" rel="noopener noreferrer"><Photo name="timetable.jpg" alt="School timetable" className="timetable"/></a></section>;
    else
        content = <section className="card"><h2>School news</h2><p>No announcements are available here at the moment. Contact the school office for current updates.</p></section>;
    return <div className="portal" data-theme={theme}><a className="skip" href="#workspace">Skip to content</a>{open && <button className="drawer-backdrop" aria-label="Close navigation" onClick={() => { setOpen(false); toggle.current?.focus(); }}/>}<aside ref={sidebar} inert={mobile && !open} className={`sidebar ${open ? 'open' : ''}`} onKeyDown={e => {
            if (!mobile || !open || e.key !== 'Tab')
                return;
            const controls = Array.from(sidebar.current?.querySelectorAll<HTMLElement>('a[href], button:not([disabled])') || []).filter(el => el.getClientRects().length);
            const first = controls[0], last = controls[controls.length - 1];
            if (e.shiftKey && document.activeElement === first) {
                e.preventDefault();
                last?.focus();
            }
            else if (!e.shiftKey && document.activeElement === last) {
                e.preventDefault();
                first?.focus();
            }
        }}><a className="brand" href={href(`/${prefix}/dashboard`)}><img src={asset('Rcculogo.png')} alt=""/><strong>Richsteve<br />Academy</strong></a><p>Utonkon · Benue State</p><button className="drawer-close secondary" onClick={() => { setOpen(false); toggle.current?.focus(); }}>Close menu</button><nav id="portal-navigation" aria-label="Portal navigation">{menus[page.Role!].map(([label, path]) => {
    const cleanCurrentPath = page.Path.replace(/\/$/, '');
    let isCurrent = false;
    if (path.includes('?')) {
        const [pBase, pQuery] = path.split('?');
        const qParam = new URLSearchParams(pQuery);
        const expectedView = qParam.get('view');
        isCurrent = cleanCurrentPath.endsWith(`/${pBase}`) && currentView === expectedView;
    } else {
        const target = `/${prefix}/${path}`.replace(/\/$/, '');
        isCurrent = (cleanCurrentPath === target ||
            (cleanCurrentPath === '/admin/attendance' && path === 'teachers') ||
            (cleanCurrentPath === '/admin/registration' && path === 'onboard') ||
            (cleanCurrentPath === '/admin/onboard' && path === 'onboard'));
    }
    return <a key={path} href={href(`/${prefix}/${path}`)} aria-current={isCurrent ? 'page' : undefined}>{label}{path === 'feedback' && !!page.NewFeedbackCount && <span> {page.NewFeedbackCount}</span>}</a>;
})}</nav><div className="profile-card"><Avatar src={avatar}/><strong>{page.ProfileName}</strong><span>{page.ProfileRoleLabel}</span></div><button id="logoutBtn" className="logout" disabled={logoutBusy} onClick={logout}>{logoutBusy ? 'Signing out…' : '↪ Logout'}</button></aside><div className="portal-main"><header className="portal-topbar"><button ref={toggle} className="portal-menu secondary" aria-expanded={open} aria-controls="portal-navigation" onClick={() => setOpen(!open)}>Menu</button><div><strong>School management</strong><p>{page.ProfileRoleLabel} portal</p></div><div className="portal-topbar-actions"><ThemeToggle /><Avatar src={avatar}/></div></header><main id="workspace" className="workspace"><p className="eyebrow">{page.ProfileRoleLabel} / Workspace</p><h1>{page.Title}</h1>{error && <Notice error>{error}</Notice>}{content}<p className="portal-foot">Richsteve Academy · Utonkon</p></main></div>{setup && page.Role === 'student' ? (
    <StudentFirstLoginModal
        scenario={page.SetupScenario || (!needsPhoto ? 'A' : 'B')}
        needsPhoto={needsPhoto}
        needsPassword={needsPassword}
        onComplete={() => {
            setSetup(false);
            setNeedsPassword(false);
            setNeedsPhoto(false);
        }}
        onPhotoUploaded={(src) => {
            setNeedsPhoto(false);
            setAvatar(src);
        }}
        onPasswordChanged={() => {
            setNeedsPassword(false);
        }}
        onLogout={logout}
        logoutBusy={logoutBusy}
    />
) : setup ? (
    <Modal title="Welcome to your school portal" onClose={() => setSetup(false)}>
        <p>Complete your account setup. You can return to this on your next visit.</p>
        {needsPassword && <PasswordForm onSaved={() => setNeedsPassword(false)}/>}
        {needsPhoto && <AvatarForm onSaved={src => { setNeedsPhoto(false); setAvatar(src); }}/>}
        {!needsPassword && !needsPhoto && <Notice>Your account setup is complete.</Notice>}
        <button className="secondary" onClick={() => setSetup(false)}>Done for now</button>
    </Modal>
) : null}</div>;
}

export function Portal() {
    return (
        <ThemeProvider>
            <PortalContent />
        </ThemeProvider>
    );
}
