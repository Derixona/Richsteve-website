import { useEffect, useState } from 'react';
import { request } from './api';
import { Field, Notice } from './components';
import { page } from './types';
import { OfficialResultSheet } from './OfficialResultSheet';
import { Modal } from './modal';

interface Result {
    subject: string;
    ca_score: number;
    exam_score: number;
    total_score: number;
    grade: string;
    remark: string;
    term: string;
    session: string;
    class: string;
    position: number;
    admin_remark: string;
}

export function Results() {
    const [child, setChild] = useState(
        String(
            page.Children?.find(c => String(c.ID) === new URLSearchParams(window.location.search).get('child_id'))?.ID ||
                page.Children?.[0]?.ID ||
                ''
        )
    ),
        [rows, setRows] = useState<Result[]>([]),
        [loading, setLoading] = useState(false),
        [error, setError] = useState(''),
        [term, setTerm] = useState(''),
        [retry, setRetry] = useState(0),
        [previewSheet, setPreviewSheet] = useState(false);

    const parent = page.Role === 'parent';

    useEffect(() => {
        if (parent && !child) return;
        const ctrl = new AbortController();
        setRows([]);
        setTerm('');
        setLoading(true);
        setError('');
        request<Result[]>(
            parent ? `/result/child-results?child_id=${child}` : '/result/my-results',
            'GET',
            undefined,
            ctrl.signal
        )
            .then(data => {
                const list = data || [];
                setRows(list);
                if (list.length) setTerm(JSON.stringify([list[0].session, list[0].term]));
            })
            .catch(e => {
                if (e.name !== 'AbortError') setError(e.message);
            })
            .finally(() => {
                if (!ctrl.signal.aborted) setLoading(false);
            });
        return () => ctrl.abort();
    }, [parent, child, retry]);

    const groups = [...new Set(rows.map(r => JSON.stringify([r.session, r.term])))];
    const selected = rows.filter(r => JSON.stringify([r.session, r.term]) === term);
    const identity = parent ? page.Children?.find(c => String(c.ID) === child) : undefined;
    const name = identity?.FullName || page.StudentName;
    const average = rows.length ? rows.reduce((n, r) => n + r.total_score, 0) / rows.length : null;
    const best = rows.reduce<Result | null>((a, r) => (!a || r.total_score > a.total_score ? r : a), null);

    return (
        <div className="stack">
            {parent && (
                <section className="card">
                    <Field label="Select a child">
                        <select
                            value={child}
                            onChange={e => setChild(e.target.value)}
                            disabled={!page.Children?.length}
                        >
                            {page.Children?.map(c => (
                                <option key={c.ID} value={c.ID}>
                                    {c.FullName} · {c.Class}
                                </option>
                            ))}
                        </select>
                    </Field>
                    {!page.Children?.length && (
                        <p>No children are linked to your account yet. Contact the school office.</p>
                    )}
                </section>
            )}

            {loading && <p role="status">Loading published results…</p>}
            {error && (
                error.includes('unable to view your result') || error.includes('Contact the admin office') ? (
                    <div className="fee-restriction-result-container">
                        <div className="fee-restriction-overlay-card">
                            <div className="lock-icon-badge" aria-hidden="true">🔒</div>
                            <h3>Fee Clearance Required</h3>
                            <p className="fee-restriction-message">
                                You are unable to view your result. Contact the admin office for more details.
                            </p>
                            <p className="fee-restriction-sub">
                                Outstanding school fees must be cleared through the bursary before term results are unlocked.
                            </p>
                            <div className="fee-restriction-actions">
                                <a href="/student/payment" className="pay-fees-btn">
                                    Make Payment Online →
                                </a>
                            </div>
                        </div>

                        {/* Non-sensitive blurred placeholder skeleton behind the blur (NO real results rendered) */}
                        <div className="blurred-skeleton-backdrop" aria-hidden="true">
                            <div className="skeleton-sheet-header">
                                <div className="skeleton-line title" />
                                <div className="skeleton-line sub" />
                            </div>
                            <div className="skeleton-table">
                                <div className="skeleton-row header" />
                                <div className="skeleton-row" />
                                <div className="skeleton-row" />
                                <div className="skeleton-row" />
                                <div className="skeleton-row" />
                                <div className="skeleton-row" />
                            </div>
                        </div>
                    </div>
                ) : (
                    <Notice error>
                        {error}
                        <p>
                            <button className="secondary" onClick={() => setRetry(n => n + 1)}>
                                Try again
                            </button>
                        </p>
                    </Notice>
                )
            )}

            {!loading && !error && (child || !parent) && (
                <>
                    <div className="metric-grid">
                        {[
                            ['Average score', average === null ? '—' : average.toFixed(1)],
                            ['Best grade', best?.grade || '—'],
                            ['Published subject records', String(rows.length)],
                            ['Latest class position', rows[0]?.position ? `${rows[0].position}` : 'Not ranked'],
                        ].map(([label, value]) => (
                            <div className="card" key={label}>
                                <p>{label}</p>
                                <strong>{value}</strong>
                            </div>
                        ))}
                    </div>

                    <section className="card results-panel">
                        <h2>Academic results · {name}</h2>
                        {rows.length === 0 ? (
                            <div className="unpublished-result-banner">
                                <p>Your result has not been published yet.</p>
                                <small>Check back once your assigned class teacher compiles and publishes this term's results.</small>
                            </div>
                        ) : (
                            <>
                                <div className="print-controls">
                                    <Field label="Term to print">
                                        <select value={term} onChange={e => setTerm(e.target.value)}>
                                            {groups.map(group => (
                                                <option key={group} value={group}>
                                                    {(JSON.parse(group) as string[]).join(' · ')}
                                                </option>
                                            ))}
                                        </select>
                                    </Field>
                                    <button onClick={() => window.print()}>Print Result</button>
                                    <button
                                        type="button"
                                        className="secondary"
                                        onClick={() => setPreviewSheet(true)}
                                    >
                                        View Official Report Card
                                    </button>
                                </div>

                                <div className="score-bars" aria-hidden="true">
                                    {selected.map(r => (
                                        <div key={r.subject}>
                                            <span>{r.subject}</span>
                                            <div>
                                                <i
                                                    style={{
                                                        width: `${Math.min(100, Math.max(0, r.total_score))}%`,
                                                    }}
                                                />
                                            </div>
                                            <strong>{r.total_score}</strong>
                                        </div>
                                    ))}
                                </div>

                                <div
                                    className="table-scroll"
                                    role="region"
                                    aria-label="Published results"
                                    tabIndex={0}
                                >
                                    <table>
                                        <thead>
                                            <tr>
                                                {['Subject', 'CA / 30', 'Exam / 70', 'Total / 100', 'Grade', 'Session', 'Term'].map(
                                                    h => (
                                                        <th key={h} scope="col">
                                                            {h}
                                                        </th>
                                                    )
                                                )}
                                            </tr>
                                        </thead>
                                        <tbody>
                                            {rows.map((r, i) => (
                                                <tr key={`${r.session}-${r.term}-${r.subject}-${i}`}>
                                                    <th scope="row">{r.subject}</th>
                                                    <td>{r.ca_score}</td>
                                                    <td>{r.exam_score}</td>
                                                    <td>{r.total_score}</td>
                                                    <td>{r.grade}</td>
                                                    <td>{r.session}</td>
                                                    <td>{r.term}</td>
                                                </tr>
                                            ))}
                                        </tbody>
                                    </table>
                                </div>

                                {groups.map(group => {
                                    const first = rows.find(r => JSON.stringify([r.session, r.term]) === group)!;
                                    return first.admin_remark ? (
                                        <div className="notice" key={group}>
                                            <strong>{first.session} · {first.term} · Admin remark</strong>
                                            <p>{first.admin_remark}</p>
                                        </div>
                                    ) : null;
                                })}
                            </>
                        )}
                    </section>
                </>
            )}

            {/* Official Student Result Sheet: rendered for print and interactive viewing */}
            {selected.length > 0 && (
                <OfficialResultSheet
                    studentName={name || 'Student'}
                    regNumber={identity?.RegNumber || page.RegNumber || '—'}
                    studentClass={identity?.Class || selected[0]?.class || page.Class || '—'}
                    session={selected[0]?.session || ''}
                    term={selected[0]?.term || ''}
                    avatarUrl={identity?.AvatarPath || page.ProfileAvatar}
                    results={selected.map(r => ({
                        subject: r.subject,
                        ca_score: r.ca_score,
                        exam_score: r.exam_score,
                        total_score: r.total_score,
                        grade: r.grade,
                        remark: r.remark,
                    }))}
                    position={selected[0]?.position}
                    adminRemark={selected[0]?.admin_remark}
                    showActions={false}
                />
            )}

            {previewSheet && selected.length > 0 && (
                <Modal
                    title={`Official Report Card · ${name}`}
                    onClose={() => setPreviewSheet(false)}
                >
                    <OfficialResultSheet
                        studentName={name || 'Student'}
                        regNumber={identity?.RegNumber || page.RegNumber || '—'}
                        studentClass={identity?.Class || selected[0]?.class || page.Class || '—'}
                        session={selected[0]?.session || ''}
                        term={selected[0]?.term || ''}
                        avatarUrl={identity?.AvatarPath || page.ProfileAvatar}
                        results={selected.map(r => ({
                            subject: r.subject,
                            ca_score: r.ca_score,
                            exam_score: r.exam_score,
                            total_score: r.total_score,
                            grade: r.grade,
                            remark: r.remark,
                        }))}
                        position={selected[0]?.position}
                        adminRemark={selected[0]?.admin_remark}
                        showActions={true}
                        onClose={() => setPreviewSheet(false)}
                    />
                </Modal>
            )}
        </div>
    );
}
