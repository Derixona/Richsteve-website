import { useState, useEffect, type FormEvent } from 'react';
import { request } from './api';
import { Notice, Field } from './components';
import { AnimatedActionButton } from './AnimatedActionButton';

// =========================================================================
// 1. MY CLASS (Class Teacher student access)
// =========================================================================
interface MyClassStudent {
    id: number;
    full_name: string;
    reg_number: string;
    gender: string;
    class: string;
    status: string;
    has_published_results: boolean;
}

interface MyClassData {
    class_id: number;
    class_name: string;
    student_count: number;
    students: MyClassStudent[];
}

export function TeacherMyClass() {
    const [data, setData] = useState<MyClassData | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [search, setSearch] = useState('');

    useEffect(() => {
        const ctrl = new AbortController();
        setLoading(true);
        setError('');

        request<MyClassData>('/teacher/my-class', 'GET', undefined, ctrl.signal)
            .then(setData)
            .catch(err => {
                if (err.name !== 'AbortError') {
                    setError(err.message || 'Failed to load My Class');
                }
            })
            .finally(() => {
                if (!ctrl.signal.aborted) setLoading(false);
            });

        return () => ctrl.abort();
    }, []);

    const filtered = (data?.students || []).filter(
        s =>
            s.full_name.toLowerCase().includes(search.toLowerCase()) ||
            s.reg_number.toLowerCase().includes(search.toLowerCase())
    );

    if (loading) return <p role="status">Loading your assigned class roster…</p>;
    if (error) return <Notice error>{error}</Notice>;
    if (!data) return <Notice>You are not currently assigned as a Class Teacher.</Notice>;

    return (
        <div className="stack">
            <div className="section-header-banner">
                <div>
                    <h2>MY CLASS — {data.class_name}</h2>
                    <p>{data.student_count} registered active students under your care.</p>
                </div>
                <div className="header-actions">
                    <a href="/teacher/attendance" className="secondary-action-btn">
                        Record Attendance →
                    </a>
                    <a href="/teacher/ca-review" className="secondary-action-btn">
                        Class CA Review →
                    </a>
                </div>
            </div>

            <section className="card">
                <div className="search-filter-row">
                    <Field label="Search Students">
                        <input
                            type="search"
                            placeholder="Filter by name or registration number…"
                            value={search}
                            onChange={e => setSearch(e.target.value)}
                        />
                    </Field>
                </div>

                <div className="table-scroll">
                    <table className="roster-table" aria-label={`Students in ${data.class_name}`}>
                        <thead>
                            <tr>
                                <th>Student Name</th>
                                <th>Reg Number</th>
                                <th>Class</th>
                                <th>Gender</th>
                                <th>Status</th>
                                <th>Action</th>
                            </tr>
                        </thead>
                        <tbody>
                            {filtered.length === 0 ? (
                                <tr>
                                    <td colSpan={6} style={{ textAlign: 'center', padding: '24px' }}>
                                        No students found matching your search.
                                    </td>
                                </tr>
                            ) : (
                                filtered.map(s => (
                                    <tr key={s.id}>
                                        <td>
                                            <strong>{s.full_name}</strong>
                                        </td>
                                        <td><code>{s.reg_number}</code></td>
                                        <td>{s.class}</td>
                                        <td>{s.gender || '—'}</td>
                                        <td>
                                            <span className={`status-badge status-${s.status}`}>
                                                {s.status}
                                            </span>
                                        </td>
                                        <td>
                                            <a
                                                href={`/teacher/ca?student_id=${s.id}`}
                                                className="table-action-link"
                                            >
                                                Enter CA Score
                                            </a>
                                        </td>
                                    </tr>
                                ))
                            )}
                        </tbody>
                    </table>
                </div>
            </section>
        </div>
    );
}

// =========================================================================
// 2. TEACHER ATTENDANCE (Twice Daily: Morning & Closing)
// =========================================================================
interface AttendanceStudentRow {
    student_id: number;
    full_name: string;
    reg_number: string;
    status: 'present' | 'absent' | 'unrecorded';
}

export function TeacherAttendance() {
    const [date, setDate] = useState(() => new Date().toISOString().split('T')[0]);
    const [period, setPeriod] = useState<'morning' | 'closing'>('morning');
    const [className, setClassName] = useState('');
    const [classID, setClassID] = useState<number>(0);
    const [students, setStudents] = useState<AttendanceStudentRow[]>([]);
    const [statuses, setStatuses] = useState<Record<number, 'present' | 'absent'>>({});
    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');
    const [success, setSuccess] = useState('');

    useEffect(() => {
        const ctrl = new AbortController();
        setLoading(true);
        setError('');
        setSuccess('');

        request<{
            class_id: number;
            class_name: string;
            date: string;
            period: string;
            students: AttendanceStudentRow[];
        }>(`/teacher/attendance/records?date=${date}&period=${period}`, 'GET', undefined, ctrl.signal)
            .then(res => {
                setClassID(res.class_id);
                setClassName(res.class_name);
                setStudents(res.students || []);
                const initMap: Record<number, 'present' | 'absent'> = {};
                for (const s of res.students || []) {
                    initMap[s.student_id] = s.status === 'absent' ? 'absent' : 'present';
                }
                setStatuses(initMap);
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
    }, [date, period]);

    const handleSave = async (e: FormEvent) => {
        e.preventDefault();
        if (saving || !classID) return;
        setSaving(true);
        setError('');
        setSuccess('');

        const records = students.map(s => ({
            student_id: s.student_id,
            status: statuses[s.student_id] || 'present',
        }));

        try {
            await request('/teacher/attendance/save', 'POST', {
                class_id: classID,
                date,
                period,
                records,
            });
            setSuccess(`Attendance for ${className} (${period} session) saved successfully.`);
        } catch (err) {
            setError((err as Error).message || 'Failed to save attendance');
        } finally {
            setSaving(false);
        }
    };

    return (
        <div className="stack">
            <div className="section-header-banner">
                <div>
                    <h2>DAILY ATTENDANCE MANAGEMENT</h2>
                    <p>Record student attendance twice daily for your assigned class ({className || 'My Class'}).</p>
                </div>
            </div>

            {error && <Notice error>{error}</Notice>}
            {success && <Notice>{success}</Notice>}

            <section className="card">
                <form onSubmit={handleSave}>
                    <div className="attendance-control-toolbar">
                        <Field label="Attendance Date">
                            <input
                                type="date"
                                value={date}
                                onChange={e => setDate(e.target.value)}
                                max={new Date().toISOString().split('T')[0]}
                                required
                            />
                        </Field>

                        <Field label="Attendance Session">
                            <select
                                value={period}
                                onChange={e => setPeriod(e.target.value as 'morning' | 'closing')}
                            >
                                <option value="morning">🌅 Morning Attendance</option>
                                <option value="closing">🌇 Closing Attendance</option>
                            </select>
                        </Field>
                    </div>

                    {loading ? (
                        <p role="status">Loading student roster…</p>
                    ) : students.length === 0 ? (
                        <p>No active students found in this class.</p>
                    ) : (
                        <div className="table-scroll">
                            <table className="attendance-marking-table" aria-label="Student attendance register">
                                <thead>
                                    <tr>
                                        <th>#</th>
                                        <th>Student Name</th>
                                        <th>Registration Number</th>
                                        <th style={{ textAlign: 'center' }}>Present</th>
                                        <th style={{ textAlign: 'center' }}>Absent</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {students.map((s, idx) => {
                                        const currentStatus = statuses[s.student_id] || 'present';
                                        return (
                                            <tr key={s.student_id}>
                                                <td>{idx + 1}</td>
                                                <td>
                                                    <strong>{s.full_name}</strong>
                                                </td>
                                                <td><code>{s.reg_number}</code></td>
                                                <td style={{ textAlign: 'center' }}>
                                                    <label className="radio-label">
                                                        <input
                                                            type="radio"
                                                            name={`status-${s.student_id}`}
                                                            value="present"
                                                            checked={currentStatus === 'present'}
                                                            onChange={() =>
                                                                setStatuses(prev => ({
                                                                    ...prev,
                                                                    [s.student_id]: 'present',
                                                                }))
                                                            }
                                                        />
                                                        <span className="present-indicator">Present</span>
                                                    </label>
                                                </td>
                                                <td style={{ textAlign: 'center' }}>
                                                    <label className="radio-label">
                                                        <input
                                                            type="radio"
                                                            name={`status-${s.student_id}`}
                                                            value="absent"
                                                            checked={currentStatus === 'absent'}
                                                            onChange={() =>
                                                                setStatuses(prev => ({
                                                                    ...prev,
                                                                    [s.student_id]: 'absent',
                                                                }))
                                                            }
                                                        />
                                                        <span className="absent-indicator">Absent</span>
                                                    </label>
                                                </td>
                                            </tr>
                                        );
                                    })}
                                </tbody>
                            </table>
                        </div>
                    )}

                    <div className="form-submit-row" style={{ marginTop: '20px' }}>
                        <AnimatedActionButton
                            type="submit"
                            disabled={saving || loading || students.length === 0}
                            aria-busy={saving}
                            className="primary-gold-btn"
                        >
                            {saving ? 'Saving Attendance…' : `Save ${period === 'morning' ? 'Morning' : 'Closing'} Attendance`}
                        </AnimatedActionButton>
                    </div>
                </form>
            </section>
        </div>
    );
}

// =========================================================================
// 3. CONTINUOUS ASSESSMENT (CA) MANAGEMENT & SCORE ENTRY
// =========================================================================
interface CAClass {
    id: number;
    name: string;
    student_count: number;
    is_my_class: boolean;
    has_subject_assignment: boolean;
}

interface CASubjectEntry {
    subject_id: number;
    subject_name: string;
    ca_score: number;
    exam_score: number;
    total_score: number;
    grade: string;
    is_editable: boolean;
    has_score: boolean;
    entered_by: string;
}

export function TeacherContinuousAssessment() {
    const [classes, setClasses] = useState<CAClass[]>([]);
    const [selectedClass, setSelectedClass] = useState<CAClass | null>(null);
    const [students, setStudents] = useState<MyClassStudent[]>([]);
    const [loadingClasses, setLoadingClasses] = useState(true);
    const [loadingStudents, setLoadingStudents] = useState(false);
    const [error, setError] = useState('');

    // Modal state for CA score entry
    const [activeStudent, setActiveStudent] = useState<MyClassStudent | null>(null);
    const [subjects, setSubjects] = useState<CASubjectEntry[]>([]);
    const [caScores, setCaScores] = useState<Record<number, number>>({});
    const [loadingEntry, setLoadingEntry] = useState(false);
    const [savingSubjectID, setSavingSubjectID] = useState<number | null>(null);
    const [modalError, setModalError] = useState('');
    const [modalSuccess, setModalSuccess] = useState('');

    useEffect(() => {
        request<CAClass[]>('/teacher/ca/classes', 'GET')
            .then(res => setClasses(res || []))
            .catch(err => setError(err.message || 'Failed to load classes'))
            .finally(() => setLoadingClasses(false));
    }, []);

    const handleSelectClass = async (c: CAClass) => {
        setSelectedClass(c);
        setLoadingStudents(true);
        setError('');
        try {
            const res = await request<{ students: MyClassStudent[] }>(`/teacher/ca/students?class_id=${c.id}`, 'GET');
            setStudents(res.students || []);
        } catch (err) {
            setError((err as Error).message || 'Failed to load class students');
        } finally {
            setLoadingStudents(false);
        }
    };

    const handleOpenEntry = async (student: MyClassStudent) => {
        if (!selectedClass) return;
        setActiveStudent(student);
        setLoadingEntry(true);
        setModalError('');
        setModalSuccess('');
        try {
            const res = await request<{ subjects: CASubjectEntry[] }>(
                `/teacher/ca/student-entry?student_id=${student.id}&class_id=${selectedClass.id}`,
                'GET'
            );
            setSubjects(res.subjects || []);
            const initMap: Record<number, number> = {};
            for (const s of res.subjects || []) {
                initMap[s.subject_id] = s.ca_score;
            }
            setCaScores(initMap);
        } catch (err) {
            setModalError((err as Error).message || 'Failed to load student subjects');
        } finally {
            setLoadingEntry(false);
        }
    };

    const handleSaveSingleCAScore = async (subject: CASubjectEntry) => {
        if (!activeStudent || !selectedClass) return;
        setSavingSubjectID(subject.subject_id);
        setModalError('');
        setModalSuccess('');

        const score = caScores[subject.subject_id] ?? 0;
        try {
            await request('/teacher/ca/save', 'POST', {
                student_id: activeStudent.id,
                class_id: selectedClass.id,
                subject_id: subject.subject_id,
                ca_score: score,
            });
            setModalSuccess(`CA score for ${subject.subject_name} saved successfully.`);
            // Update local subject line
            setSubjects(prev =>
                prev.map(s => (s.subject_id === subject.subject_id ? { ...s, ca_score: score, has_score: true } : s))
            );
        } catch (err) {
            setModalError((err as Error).message || 'Failed to save CA score');
        } finally {
            setSavingSubjectID(null);
        }
    };

    return (
        <div className="stack">
            <div className="section-header-banner">
                <div>
                    <h2>CONTINUOUS ASSESSMENT (CA) MANAGEMENT</h2>
                    <p>Select a class to record or review continuous assessment scores.</p>
                </div>
            </div>

            {error && <Notice error>{error}</Notice>}

            {/* Class Selection Cards */}
            <section className="card">
                <h3>Select Class</h3>
                {loadingClasses ? (
                    <p role="status">Loading configured classes…</p>
                ) : (
                    <div className="class-cards-grid">
                        {classes.map(c => (
                            <button
                                key={c.id}
                                type="button"
                                className={`ca-class-tile ${selectedClass?.id === c.id ? 'active' : ''}`}
                                onClick={() => handleSelectClass(c)}
                            >
                                <span className="tile-title">{c.name}</span>
                                <span className="tile-badge">{c.student_count} Students</span>
                                {c.is_my_class && <span className="my-class-pill">My Class</span>}
                                {c.has_subject_assignment && <span className="assigned-pill">Assigned Subject</span>}
                            </button>
                        ))}
                    </div>
                )}
            </section>

            {/* Students List for Selected Class */}
            {selectedClass && (
                <section className="card">
                    <div className="section-header-row">
                        <h3>CONTINUOUS ASSESSMENT — Selected Class: {selectedClass.name}</h3>
                        <span className="badge">{students.length} Students</span>
                    </div>

                    {loadingStudents ? (
                        <p role="status">Loading student list…</p>
                    ) : students.length === 0 ? (
                        <p>No registered students found in {selectedClass.name}.</p>
                    ) : (
                        <div className="table-scroll">
                            <table className="ca-students-table" aria-label={`Students in ${selectedClass.name}`}>
                                <thead>
                                    <tr>
                                        <th>Student Name</th>
                                        <th>Reg Number</th>
                                        <th>Action</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {students.map(s => (
                                        <tr key={s.id}>
                                            <td>
                                                <strong>{s.full_name}</strong>
                                            </td>
                                            <td><code>{s.reg_number}</code></td>
                                            <td>
                                                <button
                                                    type="button"
                                                    className="enter-ca-btn secondary"
                                                    onClick={() => handleOpenEntry(s)}
                                                >
                                                    Enter CA Score
                                                </button>
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    )}
                </section>
            )}

            {/* Enter CA Score Modal */}
            {activeStudent && (
                <div className="attendance-modal-backdrop" onClick={() => setActiveStudent(null)}>
                    <div
                        className="ca-entry-modal"
                        onClick={e => e.stopPropagation()}
                        role="dialog"
                        aria-labelledby="ca-modal-title"
                    >
                        <div className="day-modal-header">
                            <div>
                                <h4 id="ca-modal-title">Student CA Score Entry</h4>
                                <p className="ca-student-sub">
                                    {activeStudent.full_name} · <code>{activeStudent.reg_number}</code> · {selectedClass?.name}
                                </p>
                            </div>
                            <button
                                type="button"
                                className="day-modal-close"
                                onClick={() => setActiveStudent(null)}
                                aria-label="Close"
                            >
                                ✕
                            </button>
                        </div>

                        <div className="ca-modal-body">
                            {modalError && <Notice error>{modalError}</Notice>}
                            {modalSuccess && <Notice>{modalSuccess}</Notice>}

                            {loadingEntry ? (
                                <p role="status">Loading subject continuous assessment entries…</p>
                            ) : (
                                <div className="subjects-ca-list">
                                    {subjects.map(sub => {
                                        const isBusy = savingSubjectID === sub.subject_id;
                                        return (
                                            <div
                                                key={sub.subject_id}
                                                className={`subject-ca-card ${sub.is_editable ? 'editable' : 'readonly'}`}
                                            >
                                                <div className="subject-info">
                                                    <strong>{sub.subject_name}</strong>
                                                    <span className="permission-tag">
                                                        {sub.is_editable ? 'Editable' : 'Read Only'}
                                                    </span>
                                                </div>

                                                <div className="subject-score-input-group">
                                                    <label htmlFor={`ca-score-${sub.subject_id}`}>
                                                        CA Score (Max 30):
                                                    </label>
                                                    <input
                                                        id={`ca-score-${sub.subject_id}`}
                                                        type="number"
                                                        min={0}
                                                        max={30}
                                                        step={0.5}
                                                        disabled={!sub.is_editable || isBusy}
                                                        value={caScores[sub.subject_id] ?? ''}
                                                        onChange={e =>
                                                            setCaScores({
                                                                ...caScores,
                                                                [sub.subject_id]: parseFloat(e.target.value) || 0,
                                                            })
                                                        }
                                                    />
                                                    {sub.is_editable && (
                                                        <button
                                                            type="button"
                                                            className="save-ca-score-btn"
                                                            disabled={isBusy}
                                                            onClick={() => handleSaveSingleCAScore(sub)}
                                                        >
                                                            {isBusy ? 'Saving…' : 'Save'}
                                                        </button>
                                                    )}
                                                </div>

                                                {sub.entered_by && (
                                                    <small className="entered-by-text">
                                                        Recorded by: {sub.entered_by}
                                                    </small>
                                                )}
                                            </div>
                                        );
                                    })}
                                </div>
                            )}
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}

// =========================================================================
// 4. CLASS CA REVIEW (Categorized BY SUBJECT for Class Teachers)
// =========================================================================
interface CAReviewRecord {
    student_id: number;
    full_name: string;
    reg_number: string;
    ca_score: number;
    exam_score: number;
    total_score: number;
    grade: string;
    entered_by: string;
    status: string;
}

interface CASubjectCategory {
    subject_id: number;
    subject_name: string;
    records: CAReviewRecord[];
}

export function TeacherClassCAReview() {
    const [categories, setCategories] = useState<CASubjectCategory[]>([]);
    const [selectedSubject, setSelectedSubject] = useState<string>('');
    const [className, setClassName] = useState('');
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');

    useEffect(() => {
        request<{
            class_name: string;
            categories: CASubjectCategory[];
        }>('/teacher/ca/class-review', 'GET')
            .then(res => {
                setClassName(res.class_name);
                setCategories(res.categories || []);
                if (res.categories?.length) {
                    setSelectedSubject(res.categories[0].subject_name);
                }
            })
            .catch(err => setError(err.message || 'Failed to load class CA review'))
            .finally(() => setLoading(false));
    }, []);

    const activeCat = categories.find(c => c.subject_name === selectedSubject);

    return (
        <div className="stack">
            <div className="section-header-banner">
                <div>
                    <h2>CLASS CA REVIEW — {className || 'My Class'}</h2>
                    <p>Review continuous assessment marks submitted by subject teachers, categorized by subject.</p>
                </div>
            </div>

            {error && <Notice error>{error}</Notice>}

            {/* Subject Tabs */}
            <div className="subject-category-tabs" role="tablist">
                {categories.map(cat => (
                    <button
                        key={cat.subject_id}
                        type="button"
                        role="tab"
                        aria-selected={selectedSubject === cat.subject_name}
                        className={`subject-tab ${selectedSubject === cat.subject_name ? 'active' : ''}`}
                        onClick={() => setSelectedSubject(cat.subject_name)}
                    >
                        {cat.subject_name}
                    </button>
                ))}
            </div>

            {/* Subject Student Table */}
            <section className="card">
                <h3>{className} — {selectedSubject}</h3>

                {loading ? (
                    <p role="status">Loading CA records for {selectedSubject}…</p>
                ) : !activeCat || activeCat.records.length === 0 ? (
                    <p>No student records found for this subject.</p>
                ) : (
                    <div className="table-scroll">
                        <table className="ca-review-table" aria-label={`CA records for ${selectedSubject}`}>
                            <thead>
                                <tr>
                                    <th>Student Name</th>
                                    <th>Reg Number</th>
                                    <th>CA Score</th>
                                    <th>Exam Score</th>
                                    <th>Total</th>
                                    <th>Grade</th>
                                    <th>Entered By</th>
                                    <th>Action</th>
                                </tr>
                            </thead>
                            <tbody>
                                {activeCat.records.map(rec => (
                                    <tr key={rec.student_id}>
                                        <td>
                                            <strong>{rec.full_name}</strong>
                                        </td>
                                        <td><code>{rec.reg_number}</code></td>
                                        <td><strong>{rec.ca_score}</strong></td>
                                        <td>{rec.exam_score || '—'}</td>
                                        <td>{rec.total_score || '—'}</td>
                                        <td>
                                            <span className="grade-badge">{rec.grade || '—'}</span>
                                        </td>
                                        <td>{rec.entered_by}</td>
                                        <td>
                                            <a
                                                href={`/teacher/result-prep?student_id=${rec.student_id}&subject=${encodeURIComponent(selectedSubject)}`}
                                                className="send-to-result-link"
                                            >
                                                Send to Result Sheet →
                                            </a>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}
            </section>
        </div>
    );
}

// =========================================================================
// 5. RESULT PREPARATION (Class Teacher prepares draft result sheets)
// =========================================================================
export function TeacherResultPreparation() {
    return (
        <div className="stack">
            <div className="section-header-banner">
                <div>
                    <h2>RESULT SHEET PREPARATION</h2>
                    <p>Review imported CA components, examination scores, and calculated term totals.</p>
                </div>
            </div>

            <section className="card">
                <h3>Prepared Class Results (Drafts)</h3>
                <p>
                    Saving prepared result sheets creates drafts for administrative verification and ranking.
                    Results are not visible to students or parents until explicitly released via{' '}
                    <strong>Publish Results</strong>.
                </p>
                <div className="form-submit-row" style={{ marginTop: '20px' }}>
                    <a href="/teacher/publish-results" className="primary-gold-btn">
                        Go to Publish Results →
                    </a>
                </div>
            </section>
        </div>
    );
}

// =========================================================================
// 6. PUBLISH RESULTS (Class Teacher publishes class results)
// =========================================================================
export function TeacherPublishResults() {
    const [classID, setClassID] = useState<number>(0);
    const [className, setClassName] = useState<string>('');
    const [sessionID, setSessionID] = useState<number>(0);
    const [termID, setTermID] = useState<number>(0);
    const [sessionName, setSessionName] = useState<string>('');
    const [termName, setTermName] = useState<string>('');
    const [notifySMS, setNotifySMS] = useState<boolean>(false);
    const [publishing, setPublishing] = useState<boolean>(false);
    const [error, setError] = useState<string>('');
    const [success, setSuccess] = useState<string>('');
    const [showConfirm, setShowConfirm] = useState<boolean>(false);

    useEffect(() => {
        // Resolve teacher's assigned class
        request<{
            class_id: number;
            class_name: string;
        }>('/teacher/my-class', 'GET')
            .then(res => {
                setClassID(res.class_id);
                setClassName(res.class_name);
            })
            .catch(err => setError(err.message || 'You must be a Class Teacher to publish results'));

        // Resolve current academic session and term
        request<{
            session: { id: number; name: string };
            term?: { id: number; name: string };
        }>('/academic/current', 'GET').then(res => {
            if (res.session) {
                setSessionID(res.session.id);
                setSessionName(res.session.name);
            }
            if (res.term) {
                setTermID(res.term.id);
                setTermName(res.term.name);
            }
        });
    }, []);

    const handlePublish = async () => {
        if (publishing || !classID || !sessionID || !termID) return;
        setPublishing(true);
        setError('');
        setSuccess('');

        try {
            await request('/result/publish', 'POST', {
                class_id: classID,
                session_id: sessionID,
                term_id: termID,
                notify_sms: notifySMS,
            });
            setSuccess(`Results for ${className} (${sessionName} · ${termName}) published successfully!`);
            setShowConfirm(false);
        } catch (err) {
            setError((err as Error).message || 'Failed to publish results');
            setShowConfirm(false);
        } finally {
            setPublishing(false);
        }
    };

    return (
        <div className="stack">
            <div className="section-header-banner">
                <div>
                    <h2>PUBLISH CLASS RESULTS</h2>
                    <p>Authorize and release official term results for {className || 'your assigned class'}.</p>
                </div>
            </div>

            {error && <Notice error>{error}</Notice>}
            {success && <Notice>{success}</Notice>}

            <section className="card">
                <h3>Publication Verification Checklist</h3>
                <ul className="requirements-checklist" style={{ margin: '16px 0' }}>
                    <li><span className="check-icon" aria-hidden="true">✓</span> Assigned Class: <strong>{className || 'Loading…'}</strong></li>
                    <li><span className="check-icon" aria-hidden="true">✓</span> Academic Session: <strong>{sessionName || 'Loading…'}</strong></li>
                    <li><span className="check-icon" aria-hidden="true">✓</span> Academic Term: <strong>{termName || 'Loading…'}</strong></li>
                    <li><span className="check-icon" aria-hidden="true">✓</span> All Continuous Assessment components imported</li>
                    <li><span className="check-icon" aria-hidden="true">✓</span> Student score calculations finalized</li>
                </ul>

                <div className="sms-notify-checkbox" style={{ margin: '18px 0' }}>
                    <label>
                        <input
                            type="checkbox"
                            checked={notifySMS}
                            onChange={e => setNotifySMS(e.target.checked)}
                        />
                        <span> Send SMS text alert to parents upon publication</span>
                    </label>
                </div>

                <div className="form-submit-row">
                    <AnimatedActionButton
                        type="button"
                        className="primary-gold-btn"
                        disabled={publishing || !classID || !sessionID || !termID}
                        onClick={() => setShowConfirm(true)}
                    >
                        Publish Results for {className}
                    </AnimatedActionButton>
                </div>
            </section>

            {/* Confirmation Dialog */}
            {showConfirm && (
                <div className="attendance-modal-backdrop" onClick={() => setShowConfirm(false)}>
                    <div
                        className="attendance-day-modal confirmation-modal"
                        onClick={e => e.stopPropagation()}
                        role="dialog"
                        aria-labelledby="confirm-modal-title"
                    >
                        <div className="day-modal-header">
                            <h4 id="confirm-modal-title">Confirm Result Publication</h4>
                            <button
                                type="button"
                                className="day-modal-close"
                                onClick={() => setShowConfirm(false)}
                            >
                                ✕
                            </button>
                        </div>
                        <div className="day-modal-body">
                            <p>
                                Are you sure you want to publish the official results for{' '}
                                <strong>{className}</strong> ({sessionName} · {termName})?
                            </p>
                            <p style={{ color: '#b91c1c', fontSize: '0.88rem' }}>
                                Published results will immediately become visible to eligible students and parents.
                            </p>
                            <div className="modal-actions" style={{ display: 'flex', gap: '12px', marginTop: '20px' }}>
                                <AnimatedActionButton
                                    type="button"
                                    className="primary-gold-btn"
                                    disabled={publishing}
                                    onClick={handlePublish}
                                >
                                    {publishing ? 'Publishing…' : 'Yes, Publish Results Now'}
                                </AnimatedActionButton>
                                <button
                                    type="button"
                                    className="secondary"
                                    onClick={() => setShowConfirm(false)}
                                >
                                    Cancel
                                </button>
                            </div>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}

