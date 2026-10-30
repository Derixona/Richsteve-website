import React from 'react';
import { asset } from './types';

export interface SubjectScore {
    subject: string;
    ca_score: number;
    exam_score: number;
    total_score: number;
    grade: string;
    remark?: string;
}

export interface OfficialResultSheetProps {
    studentName: string;
    regNumber: string;
    studentClass: string;
    session: string;
    term: string;
    avatarUrl?: string;
    gender?: string;
    dateOfBirth?: string;
    results: SubjectScore[];
    position?: number | string;
    classSize?: number | string;
    adminRemark?: string;
    teacherRemark?: string;
    publishedAt?: string;
    onClose?: () => void;
    showActions?: boolean;
}

export function computeOfficialGrade(total: number): { grade: string; remark: string } {
    if (total >= 75) return { grade: 'A', remark: 'Distinction / Excellent' };
    if (total >= 65) return { grade: 'B', remark: 'Very Good' };
    if (total >= 55) return { grade: 'C', remark: 'Good / Credit' };
    if (total >= 40) return { grade: 'D', remark: 'Fair / Pass' };
    return { grade: 'E', remark: 'Fail / Needs Improvement' };
}

export function OfficialResultSheet({
    studentName,
    regNumber,
    studentClass,
    session,
    term,
    avatarUrl,
    gender,
    dateOfBirth,
    results,
    position,
    classSize,
    adminRemark,
    teacherRemark,
    publishedAt,
    onClose,
    showActions = true,
}: OfficialResultSheetProps) {
    const totalObtained = results.reduce((acc, r) => acc + (Number(r.total_score) || 0), 0);
    const totalPossible = results.length * 100;
    const average = results.length > 0 ? totalObtained / results.length : 0;
    const overallGradeInfo = computeOfficialGrade(average);

    const positionDisplay =
        position && Number(position) > 0
            ? classSize
                ? `${position} of ${classSize}`
                : `${position}`
            : 'Not ranked';

    const formattedPublishDate = publishedAt
        ? new Date(publishedAt).toLocaleDateString('en-NG', {
              year: 'numeric',
              month: 'long',
              day: 'numeric',
          })
        : new Date().toLocaleDateString('en-NG', {
              year: 'numeric',
              month: 'long',
              day: 'numeric',
          });

    return (
        <article className="official-result-sheet print-result" aria-label="Official Student Academic Report Card">
            {showActions && (
                <div className="result-sheet-screen-toolbar no-print">
                    <button
                        type="button"
                        className="btn-print-action"
                        onClick={() => window.print()}
                        title="Print official report card in A4 portrait format"
                    >
                        ⎙ Print Result
                    </button>
                    <button
                        type="button"
                        className="secondary btn-pdf-action"
                        onClick={() => window.print()}
                        title="Save report card as PDF"
                    >
                        ⤓ Download Result (PDF)
                    </button>
                    {onClose && (
                        <button type="button" className="secondary" onClick={onClose}>
                            Close Preview
                        </button>
                    )}
                </div>
            )}

            <div className="sheet-border-frame">
                {/* School Header */}
                <header className="sheet-header">
                    <div className="sheet-crest">
                        <img src={asset('Rcculogo.png')} alt="Richsteve Academy Crest" />
                    </div>
                    <div className="sheet-institution-info">
                        <h1 className="school-name">RICHSTEVE ACADEMY</h1>
                        <p className="school-subheading">Nursery · Primary &amp; Comprehensive College · Utonkon</p>
                        <p className="school-motto">“Knowledge, Character and Excellence”</p>
                        <p className="school-contact">
                            P.O. Box 24, Utonkon, Ado L.G.A., Benue State, Nigeria<br />
                            Email: info@richsteveacademy.com | Tel: +234 803 000 0000 | Web: www.richsteveacademy.com
                        </p>
                    </div>
                    <div className="sheet-doc-badge">
                        <span className="badge-tag">OFFICIAL REPORT</span>
                        <span className="badge-session">{session}</span>
                    </div>
                </header>

                <div className="sheet-title-ribbon">
                    <h2>STUDENT REPORT CARD</h2>
                </div>

                {/* Student Profile & Metadata */}
                <section className="sheet-meta-section">
                    <div className="sheet-meta-grid">
                        <div className="meta-item">
                            <span className="meta-label">Student Full Name:</span>
                            <span className="meta-value highlight-name">{studentName}</span>
                        </div>
                        <div className="meta-item">
                            <span className="meta-label">Admission / Reg No:</span>
                            <span className="meta-value">{regNumber}</span>
                        </div>
                        <div className="meta-item">
                            <span className="meta-label">Class:</span>
                            <span className="meta-value">{studentClass}</span>
                        </div>
                        <div className="meta-item">
                            <span className="meta-label">Academic Session:</span>
                            <span className="meta-value">{session}</span>
                        </div>
                        <div className="meta-item">
                            <span className="meta-label">Academic Term:</span>
                            <span className="meta-value">{term}</span>
                        </div>
                        {gender && (
                            <div className="meta-item">
                                <span className="meta-label">Gender:</span>
                                <span className="meta-value">{gender}</span>
                            </div>
                        )}
                        {dateOfBirth && (
                            <div className="meta-item">
                                <span className="meta-label">Date of Birth:</span>
                                <span className="meta-value">{dateOfBirth}</span>
                            </div>
                        )}
                        <div className="meta-item">
                            <span className="meta-label">Date Issued:</span>
                            <span className="meta-value">{formattedPublishDate}</span>
                        </div>
                    </div>

                    <div className="sheet-photo-box" aria-label="Student Profile Photograph">
                        {avatarUrl ? (
                            <img src={avatarUrl} alt={studentName} className="student-photo-img" />
                        ) : (
                            <div className="student-photo-placeholder">
                                <svg width="44" height="44" viewBox="0 0 24 24" fill="none" stroke="#64748b" strokeWidth="1.5">
                                    <path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2" />
                                    <circle cx="12" cy="7" r="4" />
                                </svg>
                                <span>STUDENT PHOTO</span>
                            </div>
                        )}
                    </div>
                </section>

                {/* Academic Performance Table */}
                <section className="sheet-table-section">
                    <table className="sheet-scores-table">
                        <thead>
                            <tr>
                                <th style={{ width: '40px' }}>S/N</th>
                                <th style={{ textAlign: 'left' }}>Subject</th>
                                <th style={{ width: '90px' }}>C.A. (30)</th>
                                <th style={{ width: '90px' }}>Exam (70)</th>
                                <th style={{ width: '95px' }}>Total (100)</th>
                                <th style={{ width: '65px' }}>Grade</th>
                                <th style={{ textAlign: 'left', width: '170px' }}>Remarks</th>
                            </tr>
                        </thead>
                        <tbody>
                            {results.length === 0 ? (
                                <tr>
                                    <td colSpan={7} style={{ textAlign: 'center', padding: '24px' }}>
                                        No subject scores recorded for this term.
                                    </td>
                                </tr>
                            ) : (
                                results.map((r, index) => {
                                    const gradeClass = `grade-badge grade-${(r.grade || 'E').toUpperCase()}`;
                                    return (
                                        <tr key={`${r.subject}-${index}`}>
                                            <td style={{ textAlign: 'center' }}>{index + 1}</td>
                                            <td className="subject-title">{r.subject}</td>
                                            <td style={{ textAlign: 'center' }}>{r.ca_score}</td>
                                            <td style={{ textAlign: 'center' }}>{r.exam_score}</td>
                                            <td style={{ textAlign: 'center', fontWeight: 'bold' }}>{r.total_score}</td>
                                            <td style={{ textAlign: 'center' }}>
                                                <span className={gradeClass}>{r.grade}</span>
                                            </td>
                                            <td style={{ textAlign: 'left' }}>{r.remark || '—'}</td>
                                        </tr>
                                    );
                                })
                            )}
                        </tbody>
                    </table>
                </section>

                {/* Performance Summary Grid */}
                <section className="sheet-summary-section">
                    <div className="summary-card">
                        <span className="summary-title">Marks Obtained</span>
                        <strong className="summary-number">
                            {totalObtained.toFixed(1)} / {totalPossible}
                        </strong>
                    </div>
                    <div className="summary-card">
                        <span className="summary-title">Cumulative Average</span>
                        <strong className="summary-number">{average.toFixed(2)}%</strong>
                    </div>
                    <div className="summary-card">
                        <span className="summary-title">Overall Grade</span>
                        <strong className="summary-number">{overallGradeInfo.grade}</strong>
                    </div>
                    <div className="summary-card">
                        <span className="summary-title">Class Position</span>
                        <strong className="summary-number">{positionDisplay}</strong>
                    </div>
                </section>

                {/* Grading System Key */}
                <section className="sheet-grading-key">
                    <span className="key-heading">RCCU Official Grading Scale:</span>
                    <div className="key-items">
                        <span><strong>A</strong>: 75–100 (Distinction)</span>
                        <span><strong>B</strong>: 65–74 (Very Good)</span>
                        <span><strong>C</strong>: 55–64 (Good / Credit)</span>
                        <span><strong>D</strong>: 40–54 (Pass)</span>
                        <span><strong>E</strong>: Below 40 (Fail)</span>
                    </div>
                </section>

                {/* Remarks & Signatures */}
                <footer className="sheet-footer-section">
                    <div className="remarks-column">
                        <div className="remark-block">
                            <strong>Class Teacher’s / Reviewer’s Remark:</strong>
                            <p>{teacherRemark || adminRemark || 'Diligent effort demonstrated throughout this academic term.'}</p>
                            <div className="signature-line">
                                <span>Teacher’s Signature</span>
                                <span>Date: {formattedPublishDate}</span>
                            </div>
                        </div>

                        {adminRemark && teacherRemark && (
                            <div className="remark-block">
                                <strong>Principal / Administrator’s Remark:</strong>
                                <p>{adminRemark}</p>
                            </div>
                        )}
                    </div>

                    <div className="seal-column">
                        <div className="official-seal-graphic" aria-label="Official RCCU Academic Seal">
                            <svg width="100" height="100" viewBox="0 0 100 100" className="seal-svg">
                                <circle cx="50" cy="50" r="46" fill="none" stroke="#002045" strokeWidth="2.5" strokeDasharray="3 2" />
                                <circle cx="50" cy="50" r="41" fill="none" stroke="#fed65b" strokeWidth="2" />
                                <circle cx="50" cy="50" r="34" fill="#002045" />
                                <text x="50" y="44" textAnchor="middle" fill="#fed65b" fontSize="7.5" fontWeight="bold">RCCU</text>
                                <text x="50" y="54" textAnchor="middle" fill="#ffffff" fontSize="6" fontWeight="bold">CERTIFIED</text>
                                <text x="50" y="63" textAnchor="middle" fill="#fed65b" fontSize="5.5">OFFICIAL</text>
                            </svg>
                            <span className="seal-caption">OFFICIAL SEAL</span>
                        </div>
                        <div className="signature-line" style={{ marginTop: '12px' }}>
                            <span>Principal’s Signature &amp; Stamp</span>
                        </div>
                    </div>
                </footer>

                <div className="sheet-disclaimer">
                    <p>
                        This academic report card is an official document of Richsteve Academy, Utonkon. Any alteration,
                        erasure, or unauthorized modification invalidates this record.
                    </p>
                </div>
            </div>
        </article>
    );
}
