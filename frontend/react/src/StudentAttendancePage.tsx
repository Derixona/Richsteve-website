import { useEffect, useState } from 'react';
import { request } from './api';
import { Notice } from './components';

export interface StudentAttendanceDay {
    date: string;
    day_number: number;
    day_of_week: number;
    is_current_month: boolean;
    is_weekend: boolean;
    morning: 'present' | 'absent' | 'not_recorded';
    closing: 'present' | 'absent' | 'not_recorded';
    daily_status: 'present' | 'absent' | 'partial' | 'not_recorded';
}

export interface AttendanceResponse {
    student_id: number;
    month: string;
    month_param: string;
    prev_month: string;
    next_month: string;
    overall_rate: number;
    days_present: number;
    days_absent: number;
    current_streak: number;
    best_streak: number;
    month_summary: {
        present: number;
        absent: number;
        streak: number;
    };
    days: StudentAttendanceDay[];
}

export function StudentAttendancePage() {
    const [monthParam, setMonthParam] = useState<string>('');
    const [data, setData] = useState<AttendanceResponse | null>(null);
    const [loading, setLoading] = useState<boolean>(true);
    const [error, setError] = useState<string>('');
    const [selectedDay, setSelectedDay] = useState<StudentAttendanceDay | null>(null);

    useEffect(() => {
        const ctrl = new AbortController();
        setLoading(true);
        setError('');

        const url = monthParam ? `/student/my-attendance?month=${monthParam}` : '/student/my-attendance';
        request<AttendanceResponse>(url, 'GET', undefined, ctrl.signal)
            .then(res => {
                setData(res);
                if (!monthParam && res.month_param) {
                    setMonthParam(res.month_param);
                }
            })
            .catch(err => {
                if (err.name !== 'AbortError') {
                    setError(err.message || 'Failed to load attendance records');
                }
            })
            .finally(() => {
                if (!ctrl.signal.aborted) setLoading(false);
            });

        return () => ctrl.abort();
    }, [monthParam]);

    const handlePrevMonth = () => {
        if (data?.prev_month) setMonthParam(data.prev_month);
    };

    const handleNextMonth = () => {
        if (data?.next_month) setMonthParam(data.next_month);
    };

    const weekdays = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

    return (
        <div className="student-attendance-container">
            {/* Header matching Reference BA53C17A */}
            <div className="attendance-header">
                <div className="attendance-title-row">
                    <h2 className="attendance-heading">My Attendance</h2>
                    <span
                        className="info-tooltip-badge"
                        title="Track your programme attendance records and streaks across morning and closing sessions."
                        aria-label="Attendance information"
                    >
                        ?
                    </span>
                </div>
                <p className="attendance-subheading">Track your programme attendance records and streaks</p>
            </div>

            {error && <Notice error>{error}</Notice>}

            {/* 5 Summary Statistics Cards */}
            <div className="attendance-stats-grid" role="region" aria-label="Attendance statistics">
                {/* 1. Overall Rate */}
                <div className="attendance-stat-card">
                    <div className="stat-icon-wrapper trend-icon">
                        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                            <polyline points="23 6 13.5 15.5 8.5 10.5 1 18" />
                            <polyline points="17 6 23 6 23 12" />
                        </svg>
                    </div>
                    <div className="stat-content">
                        <span className="stat-value">{loading ? '—' : `${data?.overall_rate ?? 0}%`}</span>
                        <span className="stat-label">Overall Rate</span>
                    </div>
                </div>

                {/* 2. Days Present */}
                <div className="attendance-stat-card">
                    <div className="stat-icon-wrapper present-icon">
                        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                            <path d="M20 6L9 17L4 12" />
                        </svg>
                    </div>
                    <div className="stat-content">
                        <span className="stat-value">{loading ? '—' : data?.days_present ?? 0}</span>
                        <span className="stat-label">Days Present</span>
                    </div>
                </div>

                {/* 3. Days Absent */}
                <div className="attendance-stat-card">
                    <div className="stat-icon-wrapper absent-icon">
                        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                            <line x1="18" y1="6" x2="6" y2="18" />
                            <line x1="6" y1="6" x2="18" y2="18" />
                        </svg>
                    </div>
                    <div className="stat-content">
                        <span className="stat-value">{loading ? '—' : data?.days_absent ?? 0}</span>
                        <span className="stat-label">Days Absent</span>
                    </div>
                </div>

                {/* 4. Current Streak */}
                <div className="attendance-stat-card">
                    <div className="stat-icon-wrapper flame-icon">
                        <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
                            <path d="M12 2c-.6 0-1.1.3-1.4.8C9.5 4.8 7 8.5 7 13c0 3.3 2.2 6 5 6s5-2.7 5-6c0-3.3-1.5-6.5-3.6-10.2C13.1 2.3 12.6 2 12 2zm0 15c-1.7 0-3-1.3-3-3 0-1.9 1.2-3.8 2.2-5.4.3-.5.9-.8 1.4-.8.5 0 1.1.3 1.4.8 1 1.6 2.2 3.5 2.2 5.4 0 1.7-1.3 3-3 3z" />
                        </svg>
                    </div>
                    <div className="stat-content">
                        <span className="stat-value">{loading ? '—' : data?.current_streak ?? 0}</span>
                        <span className="stat-label">Current Streak</span>
                    </div>
                </div>

                {/* 5. Best Streak */}
                <div className="attendance-stat-card">
                    <div className="stat-icon-wrapper award-icon">
                        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                            <circle cx="12" cy="8" r="6" />
                            <path d="M15.477 12.89L17 22l-5-3-5 3 1.523-9.11" />
                        </svg>
                    </div>
                    <div className="stat-content">
                        <span className="stat-value">{loading ? '—' : data?.best_streak ?? 0}</span>
                        <span className="stat-label">Best Streak</span>
                    </div>
                </div>
            </div>

            {/* Monthly Attendance Calendar */}
            <div className="attendance-calendar-panel" role="region" aria-label="Attendance calendar">
                {/* Calendar Header with Navigation */}
                <div className="calendar-panel-header">
                    <div>
                        <h3 className="calendar-month-heading">{data?.month || 'October 2026'}</h3>
                        <p className="calendar-month-subtext">Your attendance calendar</p>
                    </div>
                    <div className="calendar-nav-controls">
                        <button
                            type="button"
                            className="cal-nav-btn prev-btn"
                            onClick={handlePrevMonth}
                            aria-label="Previous month"
                            title="Previous month"
                        >
                            <span aria-hidden="true">‹</span>
                        </button>
                        <button
                            type="button"
                            className="cal-nav-btn next-btn"
                            onClick={handleNextMonth}
                            aria-label="Next month"
                            title="Next month"
                        >
                            <span aria-hidden="true">›</span>
                        </button>
                    </div>
                </div>

                {/* Calendar Status Summary Bar */}
                <div className="calendar-summary-bar">
                    <div className="summary-badges-left">
                        <span className="summary-badge present-badge">
                            <span className="badge-dot dot-green" aria-hidden="true" />
                            {data?.month_summary?.present ?? 0} Present
                        </span>
                        <span className="summary-badge absent-badge">
                            <span className="badge-dot dot-red" aria-hidden="true" />
                            {data?.month_summary?.absent ?? 0} Absent
                        </span>
                    </div>
                    <div className="summary-badges-right">
                        <span className="streak-badge">
                            <span className="flame-symbol" aria-hidden="true">🔥</span>
                            {data?.month_summary?.streak ?? data?.current_streak ?? 0} day streak
                        </span>
                    </div>
                </div>

                {/* 7-Column Grid */}
                <div className="calendar-grid-wrapper">
                    {/* Weekday headers */}
                    <div className="calendar-weekdays-row" role="row">
                        {weekdays.map(day => (
                            <div key={day} className="calendar-weekday-cell" role="columnheader">
                                {day}
                            </div>
                        ))}
                    </div>

                    {/* Date Cards Grid */}
                    <div className="calendar-days-grid" role="grid">
                        {data?.days?.map((d, idx) => {
                            const isPresent = d.daily_status === 'present';
                            const isAbsent = d.daily_status === 'absent';
                            const isPartial = d.daily_status === 'partial';

                            let cardClass = 'cal-day-cell';
                            if (!d.is_current_month) cardClass += ' outside-month';
                            if (isPresent) cardClass += ' day-present';
                            else if (isAbsent) cardClass += ' day-absent';
                            else if (isPartial) cardClass += ' day-partial';
                            else cardClass += ' day-neutral';

                            return (
                                <button
                                    key={`${d.date}-${idx}`}
                                    type="button"
                                    className={cardClass}
                                    onClick={() => setSelectedDay(d)}
                                    aria-label={`${d.date}: ${d.daily_status}`}
                                >
                                    <span className="cal-day-number">{d.day_number}</span>
                                    {isPresent && (
                                        <span className="cal-day-status-icon check-icon" aria-hidden="true">
                                            ✓
                                        </span>
                                    )}
                                    {isAbsent && (
                                        <span className="cal-day-status-icon cross-icon" aria-hidden="true">
                                            ✕
                                        </span>
                                    )}
                                    {isPartial && (
                                        <span className="cal-day-status-icon partial-icon" aria-hidden="true">
                                            ½
                                        </span>
                                    )}
                                </button>
                            );
                        })}
                    </div>
                </div>
            </div>

            {/* Date Details Modal / Popover */}
            {selectedDay && (
                <div className="attendance-modal-backdrop" onClick={() => setSelectedDay(null)}>
                    <div
                        className="attendance-day-modal"
                        onClick={e => e.stopPropagation()}
                        role="dialog"
                        aria-labelledby="day-modal-title"
                    >
                        <div className="day-modal-header">
                            <h4 id="day-modal-title">Attendance Details</h4>
                            <button
                                type="button"
                                className="day-modal-close"
                                onClick={() => setSelectedDay(null)}
                                aria-label="Close"
                            >
                                ✕
                            </button>
                        </div>
                        <div className="day-modal-body">
                            <p className="day-modal-date">
                                <strong>Date:</strong> {selectedDay.date}
                            </p>
                            <div className="session-status-row">
                                <span className="session-name">Morning Session:</span>
                                <span className={`status-pill status-${selectedDay.morning}`}>
                                    {selectedDay.morning === 'not_recorded' ? 'Not Recorded' : selectedDay.morning}
                                </span>
                            </div>
                            <div className="session-status-row">
                                <span className="session-name">Closing Session:</span>
                                <span className={`status-pill status-${selectedDay.closing}`}>
                                    {selectedDay.closing === 'not_recorded' ? 'Not Recorded' : selectedDay.closing}
                                </span>
                            </div>
                            <div className="session-status-row overall-row">
                                <span className="session-name">Daily Status:</span>
                                <span className={`status-pill status-${selectedDay.daily_status}`}>
                                    {selectedDay.daily_status === 'partial'
                                        ? 'Partial Attendance'
                                        : selectedDay.daily_status === 'not_recorded'
                                        ? 'Not Recorded'
                                        : selectedDay.daily_status}
                                </span>
                            </div>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}

