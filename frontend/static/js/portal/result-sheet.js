/** The printable A4 report card. */
import { el, svgEl, asset } from '../core/dom.js';

export function computeOfficialGrade(total) {
    if (total >= 75) return { grade: 'A', remark: 'Distinction / Excellent' };
    if (total >= 65) return { grade: 'B', remark: 'Very Good' };
    if (total >= 55) return { grade: 'C', remark: 'Good / Credit' };
    if (total >= 40) return { grade: 'D', remark: 'Fair / Pass' };
    return { grade: 'E', remark: 'Fail / Needs Improvement' };
}

/** Competition rank with an ordinal; absent standings are never shown as zero. */
export function subjectPositionLabel(position, entries) {
    const rank = Number(position), count = Number(entries);
    if (!Number.isInteger(rank) || rank < 1 || !Number.isInteger(count) || count < rank) return '—';
    const lastTwo = rank % 100;
    const suffix = lastTwo >= 11 && lastTwo <= 13 ? 'th' : ({ 1: 'st', 2: 'nd', 3: 'rd' }[rank % 10] || 'th');
    return `${rank}${suffix} out of ${count}`;
}

const metaItem = (label, value, valueClass = 'meta-value') => el('div', { class: 'meta-item' }, el('span', { class: 'meta-label' }, label), el('span', { class: valueClass }, value));
const center = { textAlign: 'center' };

export function OfficialResultSheet({ studentName, regNumber, studentClass, session, term, avatarUrl, gender, dateOfBirth, results, position, classSize, adminRemark, teacherRemark, publishedAt, onClose, showActions = true }) {
    const totalObtained = results.reduce((sum, r) => sum + (Number(r.total_score) || 0), 0);
    const totalPossible = results.length * 100;
    const average = results.length > 0 ? totalObtained / results.length : 0;
    const overall = computeOfficialGrade(average);
    const positionDisplay = position && Number(position) > 0 ? (classSize ? `${position} of ${classSize}` : `${position}`) : 'Not ranked';
    const issued = (publishedAt ? new Date(publishedAt) : new Date()).toLocaleDateString('en-NG', { year: 'numeric', month: 'long', day: 'numeric' });

    return el('article', { class: 'official-result-sheet print-result', 'aria-label': 'Official Student Academic Report Card' },
        showActions ? el('div', { class: 'result-sheet-screen-toolbar no-print' },
            el('button', { type: 'button', class: 'btn-print-action', title: 'Print official report card in A4 portrait format', onClick: () => window.print() }, '⎙ Print Result'),
            el('button', { type: 'button', class: 'secondary btn-pdf-action', title: 'Save report card as PDF', onClick: () => window.print() }, '⤓ Download Result (PDF)'),
            onClose ? el('button', { type: 'button', class: 'secondary', onClick: onClose }, 'Close Preview') : null) : null,
        el('div', { class: 'sheet-border-frame' },
            el('header', { class: 'sheet-header' },
                el('div', { class: 'sheet-crest' }, el('img', { src: asset('Rcculogo.png'), alt: 'Richsteve Academy Crest' })),
                el('div', { class: 'sheet-institution-info' },
                    el('h1', { class: 'school-name' }, 'RICHSTEVE ACADEMY'),
                    el('p', { class: 'school-subheading' }, 'Nursery · Primary & Comprehensive College · Utonkon'),
                    el('p', { class: 'school-motto' }, '“Knowledge, Character and Excellence”'),
                    el('p', { class: 'school-contact' }, 'P.O. Box 24, Utonkon, Ado L.G.A., Benue State, Nigeria', el('br'), 'Email: info@richsteveacademy.com | Tel: +234 803 000 0000 | Web: www.richsteveacademy.com')),
                el('div', { class: 'sheet-doc-badge' }, el('span', { class: 'badge-tag' }, 'OFFICIAL REPORT'), el('span', { class: 'badge-session' }, session))),
            el('div', { class: 'sheet-title-ribbon' }, el('h2', null, 'STUDENT REPORT CARD')),
            el('section', { class: 'sheet-meta-section' },
                el('div', { class: 'sheet-meta-grid' },
                    metaItem('Student Full Name:', studentName, 'meta-value highlight-name'),
                    metaItem('Admission / Reg No:', regNumber),
                    metaItem('Class:', studentClass),
                    metaItem('Academic Session:', session),
                    metaItem('Academic Term:', term),
                    gender ? metaItem('Gender:', gender) : null,
                    dateOfBirth ? metaItem('Date of Birth:', dateOfBirth) : null,
                    metaItem('Date Issued:', issued)),
                el('div', { class: 'sheet-photo-box', 'aria-label': 'Student Profile Photograph' },
                    avatarUrl ? el('img', { src: avatarUrl, alt: studentName, class: 'student-photo-img' }) : el('div', { class: 'student-photo-placeholder' },
                        svgEl('svg', { width: 44, height: 44, viewBox: '0 0 24 24', fill: 'none', stroke: '#64748b', 'stroke-width': 1.5 }, svgEl('path', { d: 'M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2' }), svgEl('circle', { cx: 12, cy: 7, r: 4 })),
                        el('span', null, 'STUDENT PHOTO')))),
            el('section', { class: 'sheet-table-section' },
                el('table', { class: 'sheet-scores-table' },
                    el('thead', null, el('tr', null,
                        el('th', { style: { width: '40px' } }, 'S/N'), el('th', { style: { textAlign: 'left' } }, 'Subject'), el('th', { style: { width: '90px' } }, 'C.A. (30)'), el('th', { style: { width: '90px' } }, 'Exam (70)'), el('th', { style: { width: '95px' } }, 'Total (100)'), el('th', { style: { width: '65px' } }, 'Grade'), el('th', { style: { width: '90px' } }, 'Subject Position'), el('th', { style: { textAlign: 'left', width: '125px' } }, 'Remarks'))),
                    el('tbody', null, results.length === 0
                        ? el('tr', null, el('td', { colspan: 8, style: { textAlign: 'center', padding: '24px' } }, 'No subject scores recorded for this term.'))
                        : results.map((r, index) => el('tr', null,
                            el('td', { style: center }, index + 1), el('td', { class: 'subject-title' }, r.subject), el('td', { style: center }, r.ca_score), el('td', { style: center }, r.exam_score),
                            el('td', { style: { textAlign: 'center', fontWeight: 'bold' } }, r.total_score),
                            el('td', { style: center }, el('span', { class: `grade-badge grade-${(r.grade || 'E').toUpperCase()}` }, r.grade)),
                            el('td', { style: center }, subjectPositionLabel(r.subject_position, r.subject_entries)),
                            el('td', { style: { textAlign: 'left' } }, r.remark || '—')))))),
            el('section', { class: 'sheet-summary-section' },
                [['Marks Obtained', `${totalObtained.toFixed(1)} / ${totalPossible}`], ['Cumulative Average', `${average.toFixed(2)}%`], ['Overall Grade', overall.grade], ['Class Position', positionDisplay]]
                    .map(([title, value]) => el('div', { class: 'summary-card' }, el('span', { class: 'summary-title' }, title), el('strong', { class: 'summary-number' }, value)))),
            el('section', { class: 'sheet-grading-key' },
                el('span', { class: 'key-heading' }, 'RCCU Official Grading Scale:'),
                el('div', { class: 'key-items' }, [['A', ': 75–100 (Distinction)'], ['B', ': 65–74 (Very Good)'], ['C', ': 55–64 (Good / Credit)'], ['D', ': 40–54 (Pass)'], ['E', ': Below 40 (Fail)']].map(([grade, text]) => el('span', null, el('strong', null, grade), text)))),
            el('footer', { class: 'sheet-footer-section' },
                el('div', { class: 'remarks-column' },
                    el('div', { class: 'remark-block' },
                        el('strong', null, 'Class Teacher’s / Reviewer’s Remark:'),
                        el('p', null, teacherRemark || adminRemark || 'Diligent effort demonstrated throughout this academic term.'),
                        el('div', { class: 'signature-line' }, el('span', null, 'Teacher’s Signature'), el('span', null, `Date: ${issued}`))),
                    adminRemark && teacherRemark ? el('div', { class: 'remark-block' }, el('strong', null, 'Principal / Administrator’s Remark:'), el('p', null, adminRemark)) : null),
                el('div', { class: 'seal-column' },
                    el('div', { class: 'official-seal-graphic', 'aria-label': 'Official RCCU Academic Seal' },
                        svgEl('svg', { width: 100, height: 100, viewBox: '0 0 100 100', class: 'seal-svg' },
                            svgEl('circle', { cx: 50, cy: 50, r: 46, fill: 'none', stroke: '#002045', 'stroke-width': 2.5, 'stroke-dasharray': '3 2' }),
                            svgEl('circle', { cx: 50, cy: 50, r: 41, fill: 'none', stroke: '#fed65b', 'stroke-width': 2 }),
                            svgEl('circle', { cx: 50, cy: 50, r: 34, fill: '#002045' }),
                            svgEl('text', { x: 50, y: 44, 'text-anchor': 'middle', fill: '#fed65b', 'font-size': 7.5, 'font-weight': 'bold' }, 'RCCU'),
                            svgEl('text', { x: 50, y: 54, 'text-anchor': 'middle', fill: '#ffffff', 'font-size': 6, 'font-weight': 'bold' }, 'CERTIFIED'),
                            svgEl('text', { x: 50, y: 63, 'text-anchor': 'middle', fill: '#fed65b', 'font-size': 5.5 }, 'OFFICIAL')),
                        el('span', { class: 'seal-caption' }, 'OFFICIAL SEAL')),
                    el('div', { class: 'signature-line', style: { marginTop: '12px' } }, el('span', null, 'Principal’s Signature & Stamp')))),
            el('div', { class: 'sheet-disclaimer' }, el('p', null, 'This academic report card is an official document of Richsteve Academy, Utonkon. Any alteration, erasure, or unauthorized modification invalidates this record.'))));
}
