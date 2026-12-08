/** A student's own attendance: summary cards and a month calendar. */
import { el, show, svgEl } from '../core/dom.js';
import { request } from '../core/api.js';
import { ErrorNotice, Notice } from '../core/ui.js';

const WEEKDAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const stroke = width => ({ width: 20, height: 20, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': width, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' });
const ICONS = {
    trend: () => svgEl('svg', stroke(2.2), svgEl('polyline', { points: '23 6 13.5 15.5 8.5 10.5 1 18' }), svgEl('polyline', { points: '17 6 23 6 23 12' })),
    present: () => svgEl('svg', stroke(2.5), svgEl('path', { d: 'M20 6L9 17L4 12' })),
    absent: () => svgEl('svg', stroke(2.5), svgEl('line', { x1: 18, y1: 6, x2: 6, y2: 18 }), svgEl('line', { x1: 6, y1: 6, x2: 18, y2: 18 })),
    flame: () => svgEl('svg', { width: 20, height: 20, viewBox: '0 0 24 24', fill: 'currentColor', 'aria-hidden': 'true' }, svgEl('path', { d: 'M12 2c-.6 0-1.1.3-1.4.8C9.5 4.8 7 8.5 7 13c0 3.3 2.2 6 5 6s5-2.7 5-6c0-3.3-1.5-6.5-3.6-10.2C13.1 2.3 12.6 2 12 2zm0 15c-1.7 0-3-1.3-3-3 0-1.9 1.2-3.8 2.2-5.4.3-.5.9-.8 1.4-.8.5 0 1.1.3 1.4.8 1 1.6 2.2 3.5 2.2 5.4 0 1.7-1.3 3-3 3z' })),
    award: () => svgEl('svg', stroke(2), svgEl('circle', { cx: 12, cy: 8, r: 6 }), svgEl('path', { d: 'M15.477 12.89L17 22l-5-3-5 3 1.523-9.11' })),
};
const dailyLabel = status => (status === 'partial' ? 'Partial Attendance' : status === 'not_recorded' ? 'Not Recorded' : status);
const sessionLabel = status => (status === 'not_recorded' ? 'Not Recorded' : status);

export function mountStudentAttendance(container) {
    mountAttendanceCalendar(container, { endpoint: '/student/my-attendance' });
}

export function mountParentChildAttendance(container, page) {
    const children = page.Children || [];
    const child = children.find(c => Number(c.ID) === Number(page.SelectedChildID)) || children[0];
    if (!child) { show(container, Notice('No verified children are linked to this account.')); return; }
    mountAttendanceCalendar(container, {
        endpoint: `/parent/child-attendance?child_id=${encodeURIComponent(child.ID)}`,
        title: `Attendance · ${child.FullName}`,
        subtitle: 'Read-only attendance history for your selected child',
        calendarSubtitle: 'Your child’s attendance calendar',
        compact: true,
    });
}

function mountAttendanceCalendar(container, { endpoint, title = 'My Attendance', subtitle = 'Track your programme attendance records and streaks', calendarSubtitle = 'Your attendance calendar', compact = false }) {
    let monthParam = '', data = null, loading = true, error = '', controller = null;
    const root = el('div', { class: `student-attendance-container${compact ? ' parent-attendance-compact' : ''}` });

    function openDay(day) {
        const close = () => { backdrop.remove(); document.removeEventListener('keydown', onEscape); };
        const onEscape = event => { if (event.key === 'Escape') close(); };
        const row = (name, status, label, extraClass = '') => el('div', { class: `session-status-row ${extraClass}`.trim() }, el('span', { class: 'session-name' }, name), el('span', { class: `status-pill status-${status}` }, label));
        const backdrop = el('div', { class: 'attendance-modal-backdrop', onClick: close },
            el('div', { class: 'attendance-day-modal', role: 'dialog', 'aria-labelledby': 'day-modal-title', onClick: event => event.stopPropagation() },
                el('div', { class: 'day-modal-header' }, el('h4', { id: 'day-modal-title' }, 'Attendance Details'), el('button', { type: 'button', class: 'day-modal-close', 'aria-label': 'Close', onClick: close }, '✕')),
                el('div', { class: 'day-modal-body' },
                    el('p', { class: 'day-modal-date' }, el('strong', null, 'Date:'), ` ${day.date}`),
                    row('Morning Session:', day.morning, sessionLabel(day.morning)),
                    row('Closing Session:', day.closing, sessionLabel(day.closing)),
                    row('Daily Status:', day.daily_status, dailyLabel(day.daily_status), 'overall-row'))));
        root.append(backdrop);
        document.addEventListener('keydown', onEscape);
        backdrop.querySelector('.day-modal-close').focus();
    }
    const stat = (iconClass, icon, value, label) => el('div', { class: 'attendance-stat-card' },
        el('div', { class: `stat-icon-wrapper ${iconClass}` }, icon()),
        el('div', { class: 'stat-content' }, el('span', { class: 'stat-value' }, value), el('span', { class: 'stat-label' }, label)));
    function dayCell(day) {
        const present = day.daily_status === 'present', absent = day.daily_status === 'absent', partial = day.daily_status === 'partial';
        const classes = ['cal-day-cell', !day.is_current_month && 'outside-month', present ? 'day-present' : absent ? 'day-absent' : partial ? 'day-partial' : 'day-neutral'].filter(Boolean).join(' ');
        return el('button', { type: 'button', class: classes, 'aria-label': `${day.date}: ${day.daily_status}`, onClick: () => openDay(day) },
            el('span', { class: 'cal-day-number' }, day.day_number),
            present ? el('span', { class: 'cal-day-status-icon check-icon', 'aria-hidden': 'true' }, '✓') : null,
            absent ? el('span', { class: 'cal-day-status-icon cross-icon', 'aria-hidden': 'true' }, '✕') : null,
            partial ? el('span', { class: 'cal-day-status-icon partial-icon', 'aria-hidden': 'true' }, '½') : null);
    }
    function paint() {
        const value = v => (loading ? '—' : v ?? 0);
        show(root,
            el('div', { class: 'attendance-header' },
                el('div', { class: 'attendance-title-row' }, el('h2', { class: 'attendance-heading' }, title), el('span', { class: 'info-tooltip-badge', title: 'Track your programme attendance records and streaks across morning and closing sessions.', 'aria-label': 'Attendance information' }, '?')),
                el('p', { class: 'attendance-subheading' }, subtitle)),
            error ? ErrorNotice([error, el('button', { type: 'button', class: 'secondary', onClick: () => load(monthParam) }, 'Retry attendance')]) : null,
            el('div', { class: 'attendance-stats-grid', role: 'region', 'aria-label': 'Attendance statistics' },
                stat('trend-icon', ICONS.trend, loading ? '—' : `${data?.overall_rate ?? 0}%`, 'Overall Rate'),
                stat('present-icon', ICONS.present, value(data?.days_present), 'Days Present'),
                stat('absent-icon', ICONS.absent, value(data?.days_absent), 'Days Absent'),
                stat('flame-icon', ICONS.flame, value(data?.current_streak), 'Current Streak'),
                stat('award-icon', ICONS.award, value(data?.best_streak), 'Best Streak')),
            el('div', { class: 'attendance-calendar-panel', role: 'region', 'aria-label': 'Attendance calendar' },
                el('div', { class: 'calendar-panel-header' },
                    el('div', null, el('h3', { class: 'calendar-month-heading' }, data?.month || new Date().toLocaleDateString('en-US', { month: 'long', year: 'numeric' })), el('p', { class: 'calendar-month-subtext' }, calendarSubtitle)),
                    el('div', { class: 'calendar-nav-controls' },
                        el('button', { type: 'button', class: 'cal-nav-btn prev-btn', 'aria-label': 'Previous month', title: 'Previous month', disabled: loading, onClick: () => { if (data?.prev_month) load(data.prev_month); } }, el('span', { 'aria-hidden': 'true' }, '‹')),
                        el('button', { type: 'button', class: 'cal-nav-btn next-btn', 'aria-label': 'Next month', title: 'Next month', disabled: loading, onClick: () => { if (data?.next_month) load(data.next_month); } }, el('span', { 'aria-hidden': 'true' }, '›')))),
                el('div', { class: 'calendar-summary-bar' },
                    el('div', { class: 'summary-badges-left' },
                        el('span', { class: 'summary-badge present-badge' }, el('span', { class: 'badge-dot dot-green', 'aria-hidden': 'true' }), `${data?.month_summary?.present ?? 0} Present`),
                        el('span', { class: 'summary-badge absent-badge' }, el('span', { class: 'badge-dot dot-red', 'aria-hidden': 'true' }), `${data?.month_summary?.absent ?? 0} Absent`)),
                    el('div', { class: 'summary-badges-right' }, el('span', { class: 'streak-badge' }, el('span', { class: 'flame-symbol', 'aria-hidden': 'true' }, '🔥'), `${data?.month_summary?.streak ?? data?.current_streak ?? 0} day streak`))),
                el('div', { class: 'calendar-grid-wrapper' },
                    el('div', { class: 'calendar-weekdays-row', role: 'row' }, WEEKDAYS.map(day => el('div', { class: 'calendar-weekday-cell', role: 'columnheader' }, day))),
                    el('div', { class: 'calendar-days-grid', role: 'grid' }, (data?.days || []).map(dayCell)))));
    }
    async function load(month) {
        monthParam = month || '';
        controller?.abort();
        const current = new AbortController();
        controller = current;
        loading = true;
        error = '';
        paint();
        try {
            const separator = endpoint.includes('?') ? '&' : '?';
            const result = await request(monthParam ? `${endpoint}${separator}month=${encodeURIComponent(monthParam)}` : endpoint, 'GET', undefined, current.signal);
            if (controller !== current) return;
            data = result;
            if (!monthParam && result.month_param) monthParam = result.month_param;
        } catch (err) {
            if (err.name === 'AbortError' || controller !== current) return;
            error = err.message || 'Failed to load attendance records';
        }
        loading = false;
        paint();
    }
    show(container, root);
    load();
}
