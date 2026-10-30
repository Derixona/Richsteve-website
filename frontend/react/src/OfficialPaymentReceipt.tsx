import React from 'react';
import { asset } from './types';
import { naira } from './payments';

export interface OfficialPaymentReceiptProps {
    id: number;
    studentName: string;
    studentRegNumber: string;
    studentClass: string;
    paidBy: string;
    amountPaid: number;
    datePaid: string;
    paymentStatus: string;
    approvalStatus: string;
    paymentMethod: string;
    paymentReference: string;
    feeType?: string;
    approvedBy?: string;
    approvedAt?: string;
    academicSession?: string;
    term?: string;
    onClose?: () => void;
    showActions?: boolean;
}

export function numberToWords(num: number): string {
    if (num === 0) return 'Zero';
    const a = [
        '', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine', 'Ten',
        'Eleven', 'Twelve', 'Thirteen', 'Fourteen', 'Fifteen', 'Sixteen', 'Seventeen', 'Eighteen', 'Nineteen'
    ];
    const b = ['', '', 'Twenty', 'Thirty', 'Forty', 'Fifty', 'Sixty', 'Seventy', 'Eighty', 'Ninety'];

    function convert(n: number): string {
        if (n < 20) return a[n];
        if (n < 100) return b[Math.floor(n / 10)] + (n % 10 ? '-' + a[n % 10] : '');
        if (n < 1000) return a[Math.floor(n / 100)] + ' Hundred' + (n % 100 ? ' and ' + convert(n % 100) : '');
        if (n < 1000000)
            return convert(Math.floor(n / 1000)) + ' Thousand' + (n % 1000 ? (n % 1000 < 100 ? ' and ' : ', ') + convert(n % 1000) : '');
        if (n < 1000000000)
            return convert(Math.floor(n / 1000000)) + ' Million' + (n % 1000000 ? (n % 1000000 < 100 ? ' and ' : ', ') + convert(n % 1000000) : '');
        return convert(Math.floor(n / 1000000000)) + ' Billion' + (n % 1000000000 ? (n % 1000000000 < 100 ? ' and ' : ', ') + convert(n % 1000000000) : '');
    }

    return convert(num);
}

export function nairaInWords(amount: number): string {
    if (amount <= 0 || isNaN(amount)) return 'Zero Naira Only';
    const nairaPart = Math.floor(amount);
    const koboPart = Math.round((amount - nairaPart) * 100);
    let res = numberToWords(nairaPart) + ' Naira';
    if (koboPart > 0) {
        res += ' and ' + numberToWords(koboPart) + ' Kobo';
    }
    return res + ' Only';
}

export function OfficialPaymentReceipt({
    id,
    studentName,
    studentRegNumber,
    studentClass,
    paidBy,
    amountPaid,
    datePaid,
    paymentStatus,
    approvalStatus,
    paymentMethod,
    paymentReference,
    feeType = 'School Fees',
    approvedBy,
    approvedAt,
    academicSession,
    term,
    onClose,
    showActions = true,
}: OfficialPaymentReceiptProps) {
    const isApproved = paymentStatus === 'success' && approvalStatus === 'approved';

    let formattedDate = '—';
    try {
        const d = new Date(datePaid);
        formattedDate = d.toLocaleString('en-NG', {
            year: 'numeric',
            month: 'long',
            day: 'numeric',
            hour: '2-digit',
            minute: '2-digit',
            hour12: true,
        });
    } catch {
        formattedDate = datePaid;
    }

    let formattedApprovalDate = '—';
    if (approvedAt) {
        try {
            formattedApprovalDate = new Date(approvedAt).toLocaleDateString('en-NG', {
                year: 'numeric',
                month: 'long',
                day: 'numeric',
            });
        } catch {
            formattedApprovalDate = approvedAt;
        }
    }

    const receiptNo = paymentReference ? `RCCU-${paymentReference.slice(-8).toUpperCase()}` : `RCCU-RCP-${id}`;

    return (
        <article className="official-payment-receipt print-receipt" aria-label="Official Student Payment Receipt">
            {showActions && (
                <div className="receipt-screen-toolbar no-print">
                    {isApproved && (
                        <>
                            <button
                                type="button"
                                className="btn-print-action"
                                onClick={() => window.print()}
                                title="Print official payment receipt"
                            >
                                ⎙ Print Receipt
                            </button>
                            <button
                                type="button"
                                className="secondary btn-pdf-action"
                                onClick={() => window.print()}
                                title="Save receipt as PDF"
                            >
                                ⤓ Download Receipt (PDF)
                            </button>
                        </>
                    )}
                    {onClose && (
                        <button type="button" className="secondary" onClick={onClose}>
                            Close Receipt
                        </button>
                    )}
                </div>
            )}

            {!isApproved ? (
                <div className="receipt-unapproved-notice">
                    <h3>Receipt Unavailable</h3>
                    <p>
                        Official payment receipts are only issued for payments that have been confirmed by the payment
                        gateway and approved by the Richsteve Academy administration.
                    </p>
                    <p>
                        Current Gateway Status: <strong>{paymentStatus}</strong> · School Approval Status:{' '}
                        <strong>{approvalStatus}</strong>
                    </p>
                </div>
            ) : (
                <div className="receipt-border-frame">
                    {/* Header */}
                    <header className="receipt-header">
                        <div className="receipt-brand-row">
                            <div className="receipt-crest">
                                <img src={asset('Rcculogo.png')} alt="Richsteve Academy Crest" />
                            </div>
                            <div className="receipt-institution-details">
                                <h1 className="receipt-school-name">RICHSTEVE ACADEMY</h1>
                                <p className="receipt-school-sub">Nursery · Primary &amp; Comprehensive College · Utonkon</p>
                                <p className="receipt-bursary-title">Bursary &amp; Student Financial Services</p>
                                <p className="receipt-school-address">
                                    P.O. Box 24, Utonkon, Ado L.G.A., Benue State, Nigeria<br />
                                    Email: accounts@richsteveacademy.com | Tel: +234 803 000 0000
                                </p>
                            </div>
                            <div className="receipt-status-badge-container">
                                <span className="receipt-status-badge">APPROVED &amp; CONFIRMED</span>
                                <div className="receipt-reference-box">
                                    <span className="rcp-label">RECEIPT NO</span>
                                    <strong className="rcp-val">{receiptNo}</strong>
                                </div>
                            </div>
                        </div>

                        <div className="receipt-title-bar">
                            <h2>OFFICIAL PAYMENT RECEIPT</h2>
                        </div>
                    </header>

                    {/* Metadata & Payer Information */}
                    <section className="receipt-metadata-section">
                        <div className="receipt-meta-grid">
                            <div className="meta-col">
                                <div className="meta-row">
                                    <span className="meta-lbl">Student Name:</span>
                                    <strong className="meta-val">{studentName}</strong>
                                </div>
                                <div className="meta-row">
                                    <span className="meta-lbl">Admission / Reg No:</span>
                                    <span className="meta-val">{studentRegNumber}</span>
                                </div>
                                <div className="meta-row">
                                    <span className="meta-lbl">Student Class:</span>
                                    <span className="meta-val">{studentClass}</span>
                                </div>
                                <div className="meta-row">
                                    <span className="meta-lbl">Payer (Paid By):</span>
                                    <span className="meta-val">{paidBy || studentName}</span>
                                </div>
                            </div>

                            <div className="meta-col">
                                <div className="meta-row">
                                    <span className="meta-lbl">Payment Date &amp; Time:</span>
                                    <span className="meta-val">{formattedDate} (WAT)</span>
                                </div>
                                <div className="meta-row">
                                    <span className="meta-lbl">Payment Method:</span>
                                    <span className="meta-val">{paymentMethod || 'Paystack Online Checkout'}</span>
                                </div>
                                <div className="meta-row">
                                    <span className="meta-lbl">Transaction Reference:</span>
                                    <span className="meta-val code-font">{paymentReference || '—'}</span>
                                </div>
                                {(academicSession || term) && (
                                    <div className="meta-row">
                                        <span className="meta-lbl">Session / Term:</span>
                                        <span className="meta-val">
                                            {academicSession || 'Current Session'} {term ? `· ${term}` : ''}
                                        </span>
                                    </div>
                                )}
                            </div>
                        </div>
                    </section>

                    {/* Payment Breakdown Table */}
                    <section className="receipt-table-section">
                        <table className="receipt-items-table">
                            <thead>
                                <tr>
                                    <th style={{ width: '40px' }}>#</th>
                                    <th style={{ textAlign: 'left' }}>Description / Fee Category</th>
                                    <th style={{ textAlign: 'center', width: '130px' }}>Payment Mode</th>
                                    <th style={{ textAlign: 'center', width: '130px' }}>Approval Status</th>
                                    <th style={{ textAlign: 'right', width: '150px' }}>Amount Paid</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr>
                                    <td style={{ textAlign: 'center' }}>1</td>
                                    <td>
                                        <strong>{feeType || 'School Fees'}</strong>
                                        <br />
                                        <small style={{ color: '#64748b' }}>
                                            Authorized payment credited to student balance
                                        </small>
                                    </td>
                                    <td style={{ textAlign: 'center' }}>{paymentMethod || 'Online'}</td>
                                    <td style={{ textAlign: 'center' }}>
                                        <span className="badge-approved-tag">APPROVED</span>
                                    </td>
                                    <td style={{ textAlign: 'right', fontWeight: 'bold' }}>
                                        {naira(amountPaid)}
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                    </section>

                    {/* Highlighted Amount Section (Reference 14 style) */}
                    <section className="receipt-amount-highlight-card">
                        <div className="amount-figures-wrap">
                            <span className="amount-lbl">TOTAL AMOUNT PAID:</span>
                            <span className="amount-large">{naira(amountPaid)}</span>
                        </div>
                        <div className="amount-words-wrap">
                            <span className="amount-words-lbl">Amount in Words:</span>
                            <strong className="amount-words-text">{nairaInWords(amountPaid)}</strong>
                        </div>
                    </section>

                    {/* Sign-off & Bursary Stamp */}
                    <footer className="receipt-footer-section">
                        <div className="receipt-verification-text">
                            <p className="notice-para">
                                <strong>Important Notice:</strong> This document is an official computer-generated receipt
                                issued by Richsteve Academy. Retain this receipt as permanent proof of payment for your
                                records. Questions regarding this transaction should be directed to the school bursary.
                            </p>
                            <div className="approval-meta">
                                <span>Approved By: <strong>{approvedBy || 'School Bursary'}</strong></span>
                                {approvedAt && <span> · Date Approved: <strong>{formattedApprovalDate}</strong></span>}
                            </div>
                        </div>

                        <div className="receipt-stamp-container">
                            <div className="bursary-stamp-seal" aria-label="Official Bursary Seal">
                                <svg width="95" height="95" viewBox="0 0 100 100" className="stamp-svg">
                                    <circle cx="50" cy="50" r="46" fill="none" stroke="#002045" strokeWidth="2.5" strokeDasharray="4 2" />
                                    <circle cx="50" cy="50" r="41" fill="none" stroke="#fed65b" strokeWidth="2" />
                                    <circle cx="50" cy="50" r="34" fill="#002045" />
                                    <text x="50" y="42" textAnchor="middle" fill="#fed65b" fontSize="6.5" fontWeight="bold">RCCU BURSARY</text>
                                    <text x="50" y="52" textAnchor="middle" fill="#ffffff" fontSize="7" fontWeight="bold">PAID</text>
                                    <text x="50" y="62" textAnchor="middle" fill="#fed65b" fontSize="6">APPROVED</text>
                                </svg>
                                <span className="stamp-caption">BURSARY STAMP</span>
                            </div>
                            <div className="signature-line" style={{ marginTop: '8px' }}>
                                <span>Authorized Bursary Signature</span>
                            </div>
                        </div>
                    </footer>

                    <div className="receipt-disclaimer-bar">
                        <span>Richsteve Academy · Knowledge, Character and Excellence · Official Financial Record</span>
                    </div>
                </div>
            )}
        </article>
    );
}
