import { useEffect, useState, type FormEvent } from 'react';
import { request } from './api';
import { Field, Notice } from './components';
import { Table } from './dashboards';
import { Modal } from './modal';
import { ResourceState, useResource } from './office';
import { page, href } from './types';
import { OfficialPaymentReceipt } from './OfficialPaymentReceipt';
interface Fee {
    fee_type: string;
    amount_due: number;
    amount_paid: number;
    outstanding: number;
    pending_approval: number;
}
interface Balance {
    session: {
        name: string;
    };
    term: {
        name: string;
    };
    class: string;
    fees: Fee[];
    status_text: string;
    total_due: number;
    total_paid: number;
    total_pending_approval: number;
    outstanding: number;
}
interface Payment {
    id: number;
    student_name: string;
    student_reg_number: string;
    student_class: string;
    paid_by: string;
    amount_paid: number;
    date_paid: string;
    payment_status: string;
    approval_status: string;
    payment_method: string;
    approved_by: string;
    payment_reference?: string;
    fee_type?: string;
    approved_at?: string;
    academic_session?: string;
    term?: string;
}
export const naira = (value: number) => new Intl.NumberFormat('en-NG', { style: 'currency', currency: 'NGN' }).format(value);
interface PopupOptions {
    onSuccess: (value?: {
        reference?: string;
    }) => void;
    onCancel: () => void;
    onError: (error?: {
        message?: string;
    }) => void;
}
declare global {
    interface Window {
        PaystackPop?: new () => {
            resumeTransaction: (code: string, options: PopupOptions) => void;
        };
    }
}
async function loadPaystack() {
    if (window.PaystackPop)
        return;
    await new Promise<void>((resolve, reject) => { const script = document.createElement('script'); const timeout = window.setTimeout(() => reject(new Error('Checkout script unavailable')), 10000); script.src = 'https://js.paystack.co/v2/inline.js'; script.onload = () => { clearTimeout(timeout); resolve(); }; script.onerror = () => { clearTimeout(timeout); reject(new Error('Checkout script unavailable')); }; document.head.appendChild(script); });
}
export function MakePayment() {
    const resource = useResource<Balance>('/payment/outstanding');
    const [fee, setFee] = useState<Fee | null>(null), [busy, setBusy] = useState(false), [error, setError] = useState(''), [message, setMessage] = useState('');
    async function verify(reference: string) {
        if (!reference)
            return;
        setBusy(true);
        setError('');
        setMessage('Verifying payment with the school server…');
        try {
            const result = await request<{
                payment_status: string;
            }>(`/payment/verify?reference=${encodeURIComponent(reference)}`);
            setMessage(result.payment_status === 'success' ? 'Gateway payment confirmed. School approval is separate; check your history for the current approval status.' : `Payment is ${result.payment_status}. Contact the school office if you were charged.`);
            resource.reload();
        }
        catch (err) {
            setMessage('');
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }
    useEffect(() => {
        const q = new URLSearchParams(window.location.search);
        const reference = q.get('reference') || q.get('trxref');
        if (reference)
            void verify(reference);
    }, []);
    async function pay() {
        if (!fee || busy)
            return;
        setBusy(true);
        setError('');
        setMessage('Preparing secure checkout…');
        try {
            const result = await request<{
                access_code: string;
                authorization_url: string;
                reference: string;
            }>('/payment/initialize', 'POST', { fee_type: fee.fee_type });
            setFee(null);
            try {
                await loadPaystack();
            }
            catch { /* The server's hosted checkout remains available if Popup V2 fails. */ }
            if (window.PaystackPop && result.access_code) {
                const popup = new window.PaystackPop();
                popup.resumeTransaction(result.access_code, { onSuccess: value => void verify(value?.reference || result.reference), onCancel: () => { setBusy(false); setMessage('Checkout closed. Check payment history or verify your reference if you completed payment.'); resource.reload(); }, onError: err => { setBusy(false); setMessage(''); setError(err?.message || 'Checkout could not be completed. Check payment history before retrying.'); resource.reload(); } });
            }
            else {
                const destination = new URL(result.authorization_url);
                if (destination.protocol !== 'https:' || destination.hostname !== 'checkout.paystack.com')
                    throw new Error('The gateway did not return a recognized secure checkout. Contact the school office.');
                window.location.assign(destination.href);
            }
        }
        catch (err) {
            setError((err as Error).message);
            setMessage('');
            setBusy(false);
        }
    }
    return <div className="stack"><p>Fees and payment amounts are calculated by the school server. A successful gateway transaction still requires school approval.</p>{message && <Notice>{message}</Notice>}{error && !fee && <Notice error>{error}</Notice>}<ResourceState resource={resource}/>{resource.data && <><Notice>{resource.data.session.name} · {resource.data.term.name} · {resource.data.class}<p>{resource.data.status_text}</p></Notice><div className="metric-grid">{[['Total due', resource.data.total_due], ['Approved paid', resource.data.total_paid], ['Awaiting approval', resource.data.total_pending_approval], ['Outstanding', resource.data.outstanding]].map(([label, amount]) => <section className="card" key={label}><p>{label}</p><strong>{naira(Number(amount))}</strong></section>)}</div><section className="card"><h2>Current fees</h2><Table label="Current fees" headers={['Fee', 'Due', 'Approved paid', 'Pending approval', 'Outstanding', 'Action']} rows={resource.data.fees.map(f => [f.fee_type, naira(f.amount_due), naira(f.amount_paid), naira(f.pending_approval), naira(f.outstanding), f.pending_approval > 0 ? 'Awaiting school approval' : f.outstanding <= 0 ? 'Paid' : <button disabled={busy} onClick={() => { setError(''); setFee(f); }}>Pay Now</button>])}/>{resource.data.total_pending_approval > 0 && <p>Verified payments awaiting school approval do not yet reduce the outstanding balance. Do not pay the same fee again while it is awaiting approval.</p>}<a href={href('/student/payment-history')}>View payment history →</a></section></>}<section className="card"><h2>Verify a payment reference</h2><form onSubmit={e => { e.preventDefault(); void verify(String(new FormData(e.currentTarget).get('reference') || '')); }}><fieldset disabled={busy}><Field label="Paystack reference"><input name="reference" required/></Field><button className="secondary" type="submit">Verify payment</button></fieldset></form></section>{fee && <Modal title="Continue to Paystack?" onClose={() => {
                if (!busy)
                    setFee(null);
            }}><p>{fee.fee_type} · Current outstanding: {naira(fee.outstanding)}</p><p>The school server will calculate the final amount again before opening secure checkout.</p>{error && <Notice error>{error}</Notice>}<div className="actions"><button disabled={busy} onClick={pay}>{busy ? 'Preparing checkout…' : 'Continue to Paystack'}</button><button className="secondary" disabled={busy} onClick={() => setFee(null)}>Cancel</button></div></Modal>}</div>;
}
function PaymentDetail({ id, onClose }: {
    id: number;
    onClose: () => void;
}) {
    const resource = useResource<Payment>(`/payment/${id}`), p = resource.data;
    const [showReceipt, setShowReceipt] = useState(false);
    return (
        <Modal title={showReceipt ? "Official Payment Receipt" : "Payment record"} onClose={onClose}>
            <ResourceState resource={resource}/>
            {p && (
                showReceipt ? (
                    <OfficialPaymentReceipt
                        id={p.id}
                        studentName={p.student_name}
                        studentRegNumber={p.student_reg_number}
                        studentClass={p.student_class}
                        paidBy={p.paid_by}
                        amountPaid={p.amount_paid}
                        datePaid={p.date_paid}
                        paymentStatus={p.payment_status}
                        approvalStatus={p.approval_status}
                        paymentMethod={p.payment_method}
                        paymentReference={p.payment_reference || ''}
                        feeType={p.fee_type || 'School Fees'}
                        approvedBy={p.approved_by}
                        approvedAt={p.approved_at}
                        academicSession={p.academic_session}
                        term={p.term}
                        onClose={() => setShowReceipt(false)}
                        showActions={true}
                    />
                ) : (
                    <>
                        <p><strong>{p.student_name}</strong> · {p.student_reg_number} · {p.student_class}</p>
                        {p.payment_status === 'success' && p.approval_status === 'approved' && (
                            <div style={{ margin: '0 0 16px' }}>
                                <button type="button" onClick={() => setShowReceipt(true)}>
                                    View Official Receipt
                                </button>
                            </div>
                        )}
                        <Table label="Payment details" headers={['Field', 'Value']} rows={[["Record ID", p.id], ['Amount', naira(p.amount_paid)], ['Date', new Date(p.date_paid).toLocaleString()], ['Gateway status', p.payment_status], ['School approval', p.approval_status], ['Method', p.payment_method || 'Not supplied'], ['Reference', p.payment_reference || 'Not supplied by this record'], ['Fee', p.fee_type || 'Not supplied by this record'], ['Approved by', p.approved_by || '—']]}/>
                        <p>Only gateway-successful and school-approved payments count as paid. The school’s receipt notification is sent through the existing backend workflow.</p>
                    </>
                )
            )}
        </Modal>
    );
}
export function PaymentHistory() {
    const resource = useResource<Payment[]>('/payment/all'),
        [search, setSearch] = useState(''),
        [classFilter, setClassFilter] = useState(''),
        [methodFilter, setMethodFilter] = useState(''),
        [feeFilter, setFeeFilter] = useState(''),
        [dateFrom, setDateFrom] = useState(''),
        [dateTo, setDateTo] = useState(''),
        [exporting, setExporting] = useState(false),
        [detail, setDetail] = useState<number | null>(null),
        [receiptPayment, setReceiptPayment] = useState<Payment | null>(null),
        [decision, setDecision] = useState<{
            payment: Payment;
            status: 'approved' | 'rejected';
        } | null>(null),
        [busy, setBusy] = useState(false),
        [error, setError] = useState(''),
        [message, setMessage] = useState('');

    const office = page.Role === 'admin';

    async function decide() {
        if (!decision || busy)
            return;
        setBusy(true);
        setError('');
        try {
            const result = await request<{
                message: string;
            }>(`/payment/${decision.payment.id}/update`, 'PUT', { approval_status: decision.status });
            setMessage(result.message || 'Payment approval updated.');
            setDecision(null);
            resource.reload();
        }
        catch (err) {
            setError((err as Error).message);
        }
        finally {
            setBusy(false);
        }
    }

    const list = resource.data || [];
    const approvedList = list.filter(p => p.payment_status === 'success' && p.approval_status === 'approved');
    const approvedTotal = approvedList.reduce((n, p) => n + p.amount_paid, 0);

    // Dynamic dropdown filter options from real data
    const availableClasses = Array.from(new Set(list.map(p => p.student_class).filter(Boolean))).sort();
    const availableMethods = Array.from(new Set(list.map(p => p.payment_method).filter(Boolean))).sort();
    const availableFeeTypes = Array.from(new Set(list.map(p => p.fee_type).filter(Boolean))).sort();

    // Client-side filtering matching search & dropdown criteria
    const filteredList = list.filter(p => {
        if (search) {
            const s = search.toLowerCase();
            const textMatch = `${p.student_name} ${p.student_reg_number} ${p.payment_reference || ''} ${p.payment_status} ${p.approval_status}`.toLowerCase().includes(s);
            if (!textMatch) return false;
        }
        if (classFilter && p.student_class.toLowerCase() !== classFilter.toLowerCase()) return false;
        if (methodFilter && (p.payment_method || '').toLowerCase() !== methodFilter.toLowerCase()) return false;
        if (feeFilter && (p.fee_type || '').toLowerCase() !== feeFilter.toLowerCase()) return false;
        if (dateFrom) {
            const pDate = new Date(p.date_paid);
            const fromDate = new Date(`${dateFrom}T00:00:00`);
            if (pDate < fromDate) return false;
        }
        if (dateTo) {
            const pDate = new Date(p.date_paid);
            const toDate = new Date(`${dateTo}T23:59:59.999`);
            if (pDate > toDate) return false;
        }
        return true;
    });

    const filteredApprovedCount = filteredList.filter(p => p.payment_status === 'success' && p.approval_status === 'approved').length;
    const hasActiveFilters = Boolean(search || classFilter || methodFilter || feeFilter || dateFrom || dateTo);

    async function handleExport(format: 'csv' | 'zip', onlyFiltered: boolean) {
        if (exporting || !office) return;
        setExporting(true);
        setError('');
        setMessage(
            onlyFiltered
                ? `Preparing ${format.toUpperCase()} export for ${filteredApprovedCount} filtered approved payments…`
                : `Preparing ${format.toUpperCase()} export for all ${approvedList.length} approved payments…`
        );

        try {
            const params = new URLSearchParams();
            params.set('format', format);

            if (onlyFiltered) {
                if (search) params.set('search', search);
                if (classFilter) params.set('class', classFilter);
                if (methodFilter) params.set('payment_method', methodFilter);
                if (feeFilter) params.set('fee_type', feeFilter);
                if (dateFrom) params.set('date_from', dateFrom);
                if (dateTo) params.set('date_to', dateTo);
            }

            const res = await fetch(`/admin/payments/export?${params.toString()}`, {
                method: 'GET',
                credentials: 'same-origin',
            });

            if (!res.ok) {
                let errMsg = 'Failed to download payment export';
                try {
                    const json = await res.json();
                    if (json.error) errMsg = json.error;
                } catch {
                    errMsg = `Server returned HTTP ${res.status}`;
                }
                throw new Error(errMsg);
            }

            let filename = `RCCU_Approved_Payments_${new Date().toISOString().slice(0, 10)}.${format}`;
            const disposition = res.headers.get('Content-Disposition');
            if (disposition) {
                const match = disposition.match(/filename=["']?([^"';]+)["']?/);
                if (match && match[1]) {
                    filename = match[1];
                }
            }

            const blob = await res.blob();
            const url = URL.createObjectURL(blob);
            const a = document.createElement('a');
            a.href = url;
            a.download = filename;
            document.body.appendChild(a);
            a.click();
            document.body.removeChild(a);
            URL.revokeObjectURL(url);

            setMessage(`✓ ${filename} successfully downloaded.`);
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setExporting(false);
        }
    }

    return (
        <div className="stack">
            <p>Gateway status and school approval are separate. Only successful, approved payments count toward paid fees.</p>
            {message && <Notice>{message}</Notice>}
            {error && <Notice error>{error}</Notice>}

            {resource.data && (
                <div className="metric-grid">
                    <section className="card">
                        <p>Approved successful payments</p>
                        <strong>{naira(approvedTotal)}</strong>
                    </section>
                    <section className="card">
                        <p>Awaiting approval</p>
                        <strong>{list.filter(p => p.payment_status === 'success' && p.approval_status === 'pending').length}</strong>
                    </section>
                </div>
            )}

            {office && (
                <div className="export-toolbar">
                    <div>
                        <h3 style={{ margin: '0 0 6px', color: 'var(--navy)' }}>Approved Payments Export</h3>
                        <span className="export-summary-badge">
                            {filteredApprovedCount} of {approvedList.length} approved records eligible for export
                        </span>
                    </div>
                    <div className="export-toolbar-actions">
                        <button
                            type="button"
                            className="btn-export-csv"
                            disabled={exporting || approvedList.length === 0}
                            onClick={() => void handleExport('csv', true)}
                            title="Download CSV containing filtered approved payments"
                        >
                            ⤓ Export Approved Payments (CSV)
                        </button>
                        <button
                            type="button"
                            className="btn-export-zip"
                            disabled={exporting || approvedList.length === 0}
                            onClick={() => void handleExport('zip', true)}
                            title="Download ZIP containing approved_payments.csv and student photos"
                        >
                            ⤓ Export Payments with Photos (ZIP)
                        </button>
                        {hasActiveFilters && (
                            <button
                                type="button"
                                className="secondary"
                                disabled={exporting || approvedList.length === 0}
                                onClick={() => void handleExport('csv', false)}
                                title="Export all approved payments without applying filters"
                            >
                                Export All Approved (Unfiltered)
                            </button>
                        )}
                    </div>
                </div>
            )}

            <section className="card">
                <div className="actions" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '12px' }}>
                    <button className="secondary" onClick={resource.reload} disabled={busy || resource.loading || exporting}>
                        Refresh
                    </button>
                    {hasActiveFilters && (
                        <button
                            type="button"
                            className="secondary"
                            onClick={() => {
                                setSearch('');
                                setClassFilter('');
                                setMethodFilter('');
                                setFeeFilter('');
                                setDateFrom('');
                                setDateTo('');
                            }}
                        >
                            Clear all filters
                        </button>
                    )}
                </div>

                <div className="filter-controls-grid">
                    <Field label="Search payments">
                        <input
                            type="search"
                            value={search}
                            onChange={e => setSearch(e.target.value)}
                            placeholder="Student name, reg number, reference…"
                        />
                    </Field>
                    <Field label="Filter by class">
                        <select value={classFilter} onChange={e => setClassFilter(e.target.value)}>
                            <option value="">All classes</option>
                            {availableClasses.map(c => <option key={c} value={c}>{c}</option>)}
                        </select>
                    </Field>
                    <Field label="Payment method">
                        <select value={methodFilter} onChange={e => setMethodFilter(e.target.value)}>
                            <option value="">All methods</option>
                            {availableMethods.map(m => <option key={m} value={m}>{m}</option>)}
                        </select>
                    </Field>
                    <Field label="Fee type">
                        <select value={feeFilter} onChange={e => setFeeFilter(e.target.value)}>
                            <option value="">All fee types</option>
                            {availableFeeTypes.map(f => <option key={f} value={f}>{f}</option>)}
                        </select>
                    </Field>
                    <Field label="Paid from date">
                        <input type="date" value={dateFrom} onChange={e => setDateFrom(e.target.value)} />
                    </Field>
                    <Field label="Paid to date">
                        <input type="date" value={dateTo} onChange={e => setDateTo(e.target.value)} />
                    </Field>
                </div>

                <ResourceState resource={resource} />

                {resource.data && (
                    <Table
                        label="Payment history"
                        headers={['Student / Reg No', 'Amount', 'Date', 'Gateway', 'School approval', 'Reference', 'Actions']}
                        rows={[...filteredList]
                            .sort((a, b) =>
                                Number(b.payment_status === 'success' && b.approval_status === 'pending') -
                                Number(a.payment_status === 'success' && a.approval_status === 'pending') ||
                                new Date(b.date_paid).getTime() - new Date(a.date_paid).getTime()
                            )
                            .map(p => [
                                <>
                                    {p.student_name}
                                    <br />
                                    {p.student_reg_number}
                                </>,
                                naira(p.amount_paid),
                                new Date(p.date_paid).toLocaleDateString(),
                                p.payment_status,
                                p.approval_status,
                                p.payment_reference || 'Not supplied',
                                <div className="actions">
                                    <button className="secondary" onClick={() => setDetail(p.id)}>
                                        Details
                                    </button>
                                    {p.payment_status === 'success' && p.approval_status === 'approved' && (
                                        <button
                                            type="button"
                                            className="secondary"
                                            onClick={() => setReceiptPayment(p)}
                                            title="View or print official payment receipt"
                                        >
                                            Receipt
                                        </button>
                                    )}
                                    {office && p.payment_status === 'success' && p.approval_status === 'pending' && (
                                        <>
                                            <button onClick={() => { setError(''); setDecision({ payment: p, status: 'approved' }); }}>
                                                Approve
                                            </button>
                                            <button className="secondary" onClick={() => { setError(''); setDecision({ payment: p, status: 'rejected' }); }}>
                                                Reject
                                            </button>
                                        </>
                                    )}
                                </div>,
                            ])}
                    />
                )}
            </section>

            {detail !== null && <PaymentDetail id={detail} onClose={() => setDetail(null)} />}

            {receiptPayment && (
                <Modal
                    title={`Official Receipt · ${receiptPayment.student_name}`}
                    onClose={() => setReceiptPayment(null)}
                >
                    <OfficialPaymentReceipt
                        id={receiptPayment.id}
                        studentName={receiptPayment.student_name}
                        studentRegNumber={receiptPayment.student_reg_number}
                        studentClass={receiptPayment.student_class}
                        paidBy={receiptPayment.paid_by}
                        amountPaid={receiptPayment.amount_paid}
                        datePaid={receiptPayment.date_paid}
                        paymentStatus={receiptPayment.payment_status}
                        approvalStatus={receiptPayment.approval_status}
                        paymentMethod={receiptPayment.payment_method}
                        paymentReference={receiptPayment.payment_reference || ''}
                        feeType={receiptPayment.fee_type || 'School Fees'}
                        approvedBy={receiptPayment.approved_by}
                        approvedAt={receiptPayment.approved_at}
                        academicSession={receiptPayment.academic_session}
                        term={receiptPayment.term}
                        onClose={() => setReceiptPayment(null)}
                        showActions={true}
                    />
                </Modal>
            )}

            {decision && (
                <Modal
                    title={decision.status === 'approved' ? 'Approve this payment?' : 'Reject this payment?'}
                    onClose={() => {
                        if (!busy) setDecision(null);
                    }}
                >
                    <p>{decision.payment.student_name} · {naira(decision.payment.amount_paid)}</p>
                    <p>
                        {decision.status === 'approved'
                            ? 'This accepts the gateway-confirmed payment into the student’s paid balance and triggers the existing receipt notification workflow.'
                            : 'The transaction remains gateway-confirmed, but will not count as paid. Rejection does not refund the transaction.'}
                    </p>
                    {error && <Notice error>{error}</Notice>}
                    <div className="actions">
                        <button disabled={busy} onClick={decide}>
                            {busy ? 'Saving…' : 'Confirm decision'}
                        </button>
                        <button disabled={busy} className="secondary" onClick={() => setDecision(null)}>
                            Cancel
                        </button>
                    </div>
                </Modal>
            )}
        </div>
    );
}
