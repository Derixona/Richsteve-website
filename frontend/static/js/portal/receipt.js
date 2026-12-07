/** The official payment receipt, issued only for gateway-successful, school-approved payments. */
import { el, svgEl, asset } from '../core/dom.js';
import { money as naira } from '../core/ui.js';

export function numberToWords(num) {
    if (num === 0) return 'Zero';
    const a = ['', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine', 'Ten', 'Eleven', 'Twelve', 'Thirteen', 'Fourteen', 'Fifteen', 'Sixteen', 'Seventeen', 'Eighteen', 'Nineteen'];
    const b = ['', '', 'Twenty', 'Thirty', 'Forty', 'Fifty', 'Sixty', 'Seventy', 'Eighty', 'Ninety'];
    function convert(n) {
        if (n < 20) return a[n];
        if (n < 100) return b[Math.floor(n / 10)] + (n % 10 ? '-' + a[n % 10] : '');
        if (n < 1000) return a[Math.floor(n / 100)] + ' Hundred' + (n % 100 ? ' and ' + convert(n % 100) : '');
        if (n < 1000000) return convert(Math.floor(n / 1000)) + ' Thousand' + (n % 1000 ? (n % 1000 < 100 ? ' and ' : ', ') + convert(n % 1000) : '');
        if (n < 1000000000) return convert(Math.floor(n / 1000000)) + ' Million' + (n % 1000000 ? (n % 1000000 < 100 ? ' and ' : ', ') + convert(n % 1000000) : '');
        return convert(Math.floor(n / 1000000000)) + ' Billion' + (n % 1000000000 ? (n % 1000000000 < 100 ? ' and ' : ', ') + convert(n % 1000000000) : '');
    }
    return convert(num);
}

export function nairaInWords(amount) {
    if (amount <= 0 || Number.isNaN(amount)) return 'Zero Naira Only';
    const nairaPart = Math.floor(amount);
    const koboPart = Math.round((amount - nairaPart) * 100);
    let words = numberToWords(nairaPart) + ' Naira';
    if (koboPart > 0) words += ' and ' + numberToWords(koboPart) + ' Kobo';
    return words + ' Only';
}

const metaRow = (label, value, valueNode = 'span', valueClass = 'meta-val') => el('div', { class: 'meta-row' }, el('span', { class: 'meta-lbl' }, label), el(valueNode, { class: valueClass }, value));

export function OfficialPaymentReceipt({ payment, onClose, showActions = true }) {
    const p = payment;
    const feeType = p.fee_type || 'School Fees';
    const chargeAmount = Number(p.charge_amount || 0);
    const hasCharge = chargeAmount > 0 && Number(p.fee_amount || 0) > 0;
    const feeAmount = hasCharge ? Number(p.fee_amount) : Number(p.amount_paid);
    const reference = p.payment_reference || '';
    const approved = p.payment_status === 'success' && p.approval_status === 'approved';
    const paidOn = new Date(p.date_paid).toLocaleString('en-NG', { year: 'numeric', month: 'long', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: true });
    const approvedOn = p.approved_at ? new Date(p.approved_at).toLocaleDateString('en-NG', { year: 'numeric', month: 'long', day: 'numeric' }) : '—';
    const receiptNo = reference ? `RCCU-${reference.slice(-8).toUpperCase()}` : `RCCU-RCP-${p.id}`;

    return el('article', { class: 'official-payment-receipt print-receipt', 'aria-label': 'Official Student Payment Receipt' },
        showActions ? el('div', { class: 'receipt-screen-toolbar no-print' },
            approved ? el('button', { type: 'button', class: 'btn-print-action', title: 'Print official payment receipt', onClick: () => window.print() }, '⎙ Print Receipt') : null,
            approved ? el('button', { type: 'button', class: 'secondary btn-pdf-action', title: 'Save receipt as PDF', onClick: () => window.print() }, '⤓ Download Receipt (PDF)') : null,
            onClose ? el('button', { type: 'button', class: 'secondary', onClick: onClose }, 'Close Receipt') : null) : null,
        !approved ? el('div', { class: 'receipt-unapproved-notice' },
            el('h3', null, 'Receipt Unavailable'),
            el('p', null, 'Official payment receipts are only issued for payments that have been confirmed by the payment gateway and approved by the Richsteve Academy administration.'),
            el('p', null, 'Current Gateway Status: ', el('strong', null, p.payment_status), ' · School Approval Status: ', el('strong', null, p.approval_status)))
            : el('div', { class: 'receipt-border-frame' },
                el('header', { class: 'receipt-header' },
                    el('div', { class: 'receipt-brand-row' },
                        el('div', { class: 'receipt-crest' }, el('img', { src: asset('Rcculogo.png'), alt: 'Richsteve Academy Crest' })),
                        el('div', { class: 'receipt-institution-details' },
                            el('h1', { class: 'receipt-school-name' }, 'RICHSTEVE ACADEMY'),
                            el('p', { class: 'receipt-school-sub' }, 'Nursery · Primary & Comprehensive College · Utonkon'),
                            el('p', { class: 'receipt-bursary-title' }, 'Bursary & Student Financial Services'),
                            el('p', { class: 'receipt-school-address' }, 'P.O. Box 24, Utonkon, Ado L.G.A., Benue State, Nigeria', el('br'), 'Email: accounts@richsteveacademy.com | Tel: +234 803 000 0000')),
                        el('div', { class: 'receipt-status-badge-container' },
                            el('span', { class: 'receipt-status-badge' }, 'APPROVED & CONFIRMED'),
                            el('div', { class: 'receipt-reference-box' }, el('span', { class: 'rcp-label' }, 'RECEIPT NO'), el('strong', { class: 'rcp-val' }, receiptNo)))),
                    el('div', { class: 'receipt-title-bar' }, el('h2', null, 'OFFICIAL PAYMENT RECEIPT'))),
                el('section', { class: 'receipt-metadata-section' }, el('div', { class: 'receipt-meta-grid' },
                    el('div', { class: 'meta-col' },
                        metaRow('Student Name:', p.student_name, 'strong'),
                        metaRow('Admission / Reg No:', p.student_reg_number),
                        metaRow('Student Class:', p.student_class),
                        metaRow('Payer (Paid By):', p.paid_by || p.student_name)),
                    el('div', { class: 'meta-col' },
                        metaRow('Payment Date & Time:', `${paidOn} (WAT)`),
                        metaRow('Payment Method:', p.payment_method || 'Paystack Online Checkout'),
                        metaRow('Transaction Reference:', reference || '—', 'span', 'meta-val code-font'),
                        p.academic_session || p.term ? metaRow('Session / Term:', `${p.academic_session || 'Current Session'} ${p.term ? `· ${p.term}` : ''}`) : null))),
                el('section', { class: 'receipt-table-section' }, el('table', { class: 'receipt-items-table' },
                    el('thead', null, el('tr', null, el('th', { style: { width: '40px' } }, '#'), el('th', { style: { textAlign: 'left' } }, 'Description / Fee Category'), el('th', { style: { textAlign: 'center', width: '130px' } }, 'Payment Mode'), el('th', { style: { textAlign: 'center', width: '130px' } }, 'Approval Status'), el('th', { style: { textAlign: 'right', width: '150px' } }, 'Amount Paid'))),
                    el('tbody', null, el('tr', null,
                        el('td', { style: { textAlign: 'center' } }, '1'),
                        el('td', null, el('strong', null, feeType), el('br'), el('small', { style: { color: '#64748b' } }, 'Authorized payment credited to student balance')),
                        el('td', { style: { textAlign: 'center' } }, p.payment_method || 'Online'),
                        el('td', { style: { textAlign: 'center' } }, el('span', { class: 'badge-approved-tag' }, 'APPROVED')),
                        el('td', { style: { textAlign: 'right', fontWeight: 'bold' } }, naira(feeAmount))),
                    hasCharge ? el('tr', null,
                        el('td', { style: { textAlign: 'center' } }, '2'),
                        el('td', null, el('strong', null, 'School payment charge'), el('br'), el('small', { style: { color: '#64748b' } }, 'The school\'s own charge for paying online — separate from Paystack\'s processing fee')),
                        el('td', { style: { textAlign: 'center' } }, p.payment_method || 'Online'),
                        el('td', { style: { textAlign: 'center' } }, el('span', { class: 'badge-approved-tag' }, 'APPROVED')),
                        el('td', { style: { textAlign: 'right', fontWeight: 'bold' } }, naira(chargeAmount))) : null))),
                el('section', { class: 'receipt-amount-highlight-card' },
                    el('div', { class: 'amount-figures-wrap' }, el('span', { class: 'amount-lbl' }, 'TOTAL AMOUNT PAID:'), el('span', { class: 'amount-large' }, naira(p.amount_paid))),
                    el('div', { class: 'amount-words-wrap' }, el('span', { class: 'amount-words-lbl' }, 'Amount in Words:'), el('strong', { class: 'amount-words-text' }, nairaInWords(p.amount_paid)))),
                el('footer', { class: 'receipt-footer-section' },
                    el('div', { class: 'receipt-verification-text' },
                        el('p', { class: 'notice-para' }, el('strong', null, 'Important Notice:'), ' This document is an official computer-generated receipt issued by Richsteve Academy. Retain this receipt as permanent proof of payment for your records. Questions regarding this transaction should be directed to the school bursary.'),
                        el('div', { class: 'approval-meta' }, el('span', null, 'Approved By: ', el('strong', null, p.approved_by || 'School Bursary')), p.approved_at ? el('span', null, ' · Date Approved: ', el('strong', null, approvedOn)) : null)),
                    el('div', { class: 'receipt-stamp-container' },
                        el('div', { class: 'bursary-stamp-seal', 'aria-label': 'Official Bursary Seal' },
                            svgEl('svg', { width: 95, height: 95, viewBox: '0 0 100 100', class: 'stamp-svg' },
                                svgEl('circle', { cx: 50, cy: 50, r: 46, fill: 'none', stroke: '#002045', 'stroke-width': 2.5, 'stroke-dasharray': '4 2' }),
                                svgEl('circle', { cx: 50, cy: 50, r: 41, fill: 'none', stroke: '#fed65b', 'stroke-width': 2 }),
                                svgEl('circle', { cx: 50, cy: 50, r: 34, fill: '#002045' }),
                                svgEl('text', { x: 50, y: 42, 'text-anchor': 'middle', fill: '#fed65b', 'font-size': 6.5, 'font-weight': 'bold' }, 'RCCU BURSARY'),
                                svgEl('text', { x: 50, y: 52, 'text-anchor': 'middle', fill: '#ffffff', 'font-size': 7, 'font-weight': 'bold' }, 'PAID'),
                                svgEl('text', { x: 50, y: 62, 'text-anchor': 'middle', fill: '#fed65b', 'font-size': 6 }, 'APPROVED')),
                            el('span', { class: 'stamp-caption' }, 'BURSARY STAMP')),
                        el('div', { class: 'signature-line', style: { marginTop: '8px' } }, el('span', null, 'Authorized Bursary Signature')))),
                el('div', { class: 'receipt-disclaimer-bar' }, el('span', null, 'Richsteve Academy · Knowledge, Character and Excellence · Official Financial Record'))));
}
