/**
 * Paying fees and reviewing payments. All amounts come from the server, and a payment
 * counts only after the server verifies it with Paystack and the school approves it:
 * nothing the browser reports can mark a payment successful. The secret key never
 * reaches this code; the browser sees only the one-time access code for its own checkout.
 */
import { el, frag, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { createResource, ErrorNotice, Field, Modal, money as naira, Notice, ResourceState, Table } from '../core/ui.js';
import { OfficialPaymentReceipt } from './receipt.js';

const contents = place;

async function loadPaystack() {
    if (window.PaystackPop) return;
    await new Promise((resolve, reject) => {
        const script = document.createElement('script');
        const timeout = setTimeout(() => reject(new Error('Checkout script unavailable')), 10000);
        script.src = 'https://js.paystack.co/v2/inline.js';
        script.onload = () => { clearTimeout(timeout); resolve(); };
        script.onerror = () => { clearTimeout(timeout); reject(new Error('Checkout script unavailable')); };
        document.head.append(script);
    });
}

/** Only ever leaves the site for Paystack's own hosted checkout. */
export function checkoutURL(value) {
    const destination = new URL(value);
    if (destination.protocol !== 'https:' || destination.hostname !== 'checkout.paystack.com') throw new Error('The gateway did not return a recognized secure checkout. Contact the school office.');
    return destination.href;
}

export function mountMakePayment(container) {
    let busy = false, error = '', message = '';
    const noticeHost = contents(), balanceHost = contents();
    const verifyFieldset = el('fieldset', null, Field('Paystack reference', el('input', { name: 'reference', required: true })), el('button', { class: 'secondary', type: 'submit' }, 'Verify payment'));
    const resource = createResource('/payment/outstanding', paint);
    const paintNotices = () => show(noticeHost, message ? Notice(message) : null, error ? ErrorNotice(error) : null);
    function setBusy(next) { busy = next; verifyFieldset.disabled = busy; paint(); }

    async function verify(reference) {
        if (!reference) return;
        error = '';
        message = 'Verifying payment with the school server…';
        paintNotices();
        setBusy(true);
        try {
            const result = await request(`/payment/verify?reference=${encodeURIComponent(reference)}`);
            message = result.payment_status === 'success' ? 'Gateway payment confirmed. School approval is separate; check your history for the current approval status.' : `Payment is ${result.payment_status}. Contact the school office if you were charged.`;
            resource.reload();
        } catch (err) {
            message = '';
            error = err.message;
        }
        paintNotices();
        setBusy(false);
    }
    function confirmPay(fee) {
        error = '';
        paintNotices();
        const slot = place();
        const yes = el('button', { type: 'button', onClick: pay }, 'Continue to Paystack');
        const no = el('button', { type: 'button', class: 'secondary', onClick: dismiss }, 'Cancel');
        function dismiss() { if (!busy) modal.close(); }
        async function pay() {
            if (busy) return;
            yes.disabled = no.disabled = true;
            yes.textContent = 'Preparing checkout…';
            show(slot);
            message = 'Preparing secure checkout…';
            paintNotices();
            setBusy(true);
            try {
                const result = await request('/payment/initialize', 'POST', { fee_type: fee.fee_type });
                modal.close();
                // The server's hosted checkout remains available if the popup script fails.
                try { await loadPaystack(); } catch { /* falls through to the redirect */ }
                if (window.PaystackPop && result.access_code) {
                    new window.PaystackPop().resumeTransaction(result.access_code, {
                        onSuccess: value => void verify(value?.reference || result.reference),
                        onCancel: () => { message = 'Checkout closed. Check payment history or verify your reference if you completed payment.'; paintNotices(); setBusy(false); resource.reload(); },
                        onError: err => { message = ''; error = err?.message || 'Checkout could not be completed. Check payment history before retrying.'; paintNotices(); setBusy(false); resource.reload(); },
                    });
                } else {
                    window.location.assign(checkoutURL(result.authorization_url));
                }
            } catch (err) {
                message = '';
                paintNotices();
                setBusy(false);
                if (modal.node.isConnected) {
                    yes.disabled = no.disabled = false;
                    yes.textContent = 'Continue to Paystack';
                    show(slot, ErrorNotice(err.message));
                } else {
                    error = err.message;
                    paintNotices();
                }
            }
        }
        const modalChildren = [
            el('p', null, `${fee.fee_type} · Current outstanding: ${naira(fee.outstanding)}`),
        ];
        if (fee.can_proceed_online === false && fee.rejection_reason) {
            modalChildren.push(el('p', { style: { color: 'var(--text-danger, #d32f2f)', fontWeight: 'bold' } }, fee.rejection_reason));
            yes.disabled = true;
        } else if (fee.total_charges > 0 && Array.isArray(fee.charges_breakdown) && fee.charges_breakdown.length > 0) {
            modalChildren.push(el('div', { style: { margin: '12px 0', padding: '10px 14px', background: 'var(--surface-2, #f5f5f5)', borderRadius: '6px' } }, [
                el('div', { style: { display: 'flex', justifyContent: 'space-between', marginBottom: '6px' } }, [el('span', null, 'Tuition / School Fee:'), el('strong', null, naira(fee.outstanding))]),
                ...fee.charges_breakdown.map(c => el('div', { style: { display: 'flex', justifyContent: 'space-between', marginBottom: '4px', fontSize: '0.9em', color: 'var(--text-muted)' } }, [el('span', null, `${c.name}:`), el('span', null, naira(c.amount_naira))])),
                el('div', { style: { display: 'flex', justifyContent: 'space-between', borderTop: '1px solid var(--border, #ddd)', paddingTop: '6px', marginTop: '6px', fontWeight: 'bold' } }, [el('span', null, 'Total Payable:'), el('span', null, naira(fee.gross_payable || fee.outstanding))]),
            ]));
        } else {
            modalChildren.push(el('p', null, 'The school server will calculate the final amount again before opening secure checkout.'));
        }
        modalChildren.push(slot, el('div', { class: 'actions' }, yes, no));
        const modal = Modal({ title: 'Continue to Paystack?', onClose: dismiss, children: modalChildren });
    }
    function paint() {
        const d = resource.data;
        show(balanceHost, ResourceState(resource), d ? frag(
            Notice([`${d.session.name} · ${d.term.name} · ${d.class}`, el('p', null, d.status_text)]),
            el('div', { class: 'metric-grid' }, [['Total due', d.total_due], ['Approved paid', d.total_paid], ['Awaiting approval', d.total_pending_approval], ['Outstanding', d.outstanding]].map(([label, amount]) => el('section', { class: 'card' }, el('p', null, label), el('strong', null, naira(Number(amount)))))),
            el('section', { class: 'card' },
                el('h2', null, 'Current fees'),
                Table({ label: 'Current fees', headers: ['Fee', 'Due', 'Approved paid', 'Pending approval', 'Outstanding', 'Action'], rows: d.fees.map(f => [
                    f.fee_type, naira(f.amount_due), naira(f.amount_paid), naira(f.pending_approval), naira(f.outstanding),
                    f.pending_approval > 0 ? 'Awaiting school approval' : f.outstanding <= 0 ? 'Paid' : el('button', { type: 'button', disabled: busy, onClick: () => confirmPay(f) }, 'Pay Now')]) }),
                d.total_pending_approval > 0 ? el('p', null, 'Verified payments awaiting school approval do not yet reduce the outstanding balance. Do not pay the same fee again while it is awaiting approval.') : null,
                el('a', { href: '/student/payment-history' }, 'View payment history →'))) : null);
    }
    const verifyForm = el('form', { onSubmit: event => { event.preventDefault(); void verify(String(new FormData(verifyForm).get('reference') || '')); } }, verifyFieldset);
    show(container, el('div', { class: 'stack' },
        el('p', null, 'Fees and payment amounts are calculated by the school server. A successful gateway transaction still requires school approval.'),
        noticeHost, balanceHost,
        el('section', { class: 'card' }, el('h2', null, 'Verify a payment reference'), verifyForm)));
    paint();
    const query = new URLSearchParams(window.location.search);
    const reference = query.get('reference') || query.get('trxref');
    if (reference) void verify(reference);
}

function openReceipt(payment) {
    const modal = Modal({ title: `Official Receipt · ${payment.student_name}`, onClose: () => modal.close(), children: [OfficialPaymentReceipt({ payment, onClose: () => modal.close() })] });
}

function openPaymentDetail(id) {
    let showReceipt = false;
    const body = contents();
    const resource = createResource(`/payment/${id}`, paint);
    function paint() {
        const p = resource.data;
        const heading = modal?.node.querySelector('.dialog-header h2');
        if (heading) heading.textContent = showReceipt ? 'Official Payment Receipt' : 'Payment record';
        if (!p) { show(body, ResourceState(resource)); return; }
        show(body, showReceipt ? OfficialPaymentReceipt({ payment: p, onClose: () => { showReceipt = false; paint(); } }) : frag(
            el('p', null, el('strong', null, p.student_name), ` · ${p.student_reg_number} · ${p.student_class}`),
            p.payment_status === 'success' && p.approval_status === 'approved' ? el('div', { style: { margin: '0 0 16px' } }, el('button', { type: 'button', onClick: () => { showReceipt = true; paint(); } }, 'View Official Receipt')) : null,
            Table({ label: 'Payment details', headers: ['Field', 'Value'], rows: [['Record ID', p.id], ['Amount', naira(p.amount_paid)], ['Date', new Date(p.date_paid).toLocaleString()], ['Gateway status', p.payment_status], ['School approval', p.approval_status], ['Method', p.payment_method || 'Not supplied'], ['Reference', p.payment_reference || 'Not supplied by this record'], ['Fee', p.fee_type || 'Not supplied by this record'], ['Approved by', p.approved_by || '—']] }),
            el('p', null, 'Only gateway-successful and school-approved payments count as paid. The school’s receipt notification is sent through the existing backend workflow.')));
    }
    const modal = Modal({ title: 'Payment record', onClose: () => { resource.cancel(); modal.close(); }, children: [body] });
    paint();
}

const uniqueSorted = values => Array.from(new Set(values.filter(Boolean))).sort();

export function mountPaymentHistory(container, page) {
    const office = page.Role === 'admin';
    const filters = { search: '', cls: '', method: '', fee: '', from: '', to: '' };
    let exporting = false, busy = false;
    const noticeHost = contents(), metricsHost = contents(), exportHost = contents(), tableHost = contents(), clearHost = contents();
    const setNotice = (message, error) => show(noticeHost, message ? Notice(message) : null, error ? ErrorNotice(error) : null);
    const refresh = el('button', { class: 'secondary', type: 'button', onClick: () => resource.reload() }, 'Refresh');
    const searchInput = el('input', { type: 'search', placeholder: 'Student name, reg number, reference…', onInput: e => { filters.search = e.target.value; paintTable(); } });
    const classSelect = el('select', { onChange: e => { filters.cls = e.target.value; paintTable(); } });
    const methodSelect = el('select', { onChange: e => { filters.method = e.target.value; paintTable(); } });
    const feeSelect = el('select', { onChange: e => { filters.fee = e.target.value; paintTable(); } });
    const fromInput = el('input', { type: 'date', onChange: e => { filters.from = e.target.value; paintTable(); } });
    const toInput = el('input', { type: 'date', onChange: e => { filters.to = e.target.value; paintTable(); } });
    const resource = createResource('/payment/all', paintAll);

    const list = () => resource.data || [];
    const isApproved = p => p.payment_status === 'success' && p.approval_status === 'approved';
    const isAwaiting = p => p.payment_status === 'success' && p.approval_status === 'pending';
    const hasFilters = () => Object.values(filters).some(Boolean);

    function filtered() {
        return list().filter(p => {
            if (filters.search && !`${p.student_name} ${p.student_reg_number} ${p.payment_reference || ''} ${p.payment_status} ${p.approval_status}`.toLowerCase().includes(filters.search.toLowerCase())) return false;
            if (filters.cls && p.student_class.toLowerCase() !== filters.cls.toLowerCase()) return false;
            if (filters.method && (p.payment_method || '').toLowerCase() !== filters.method.toLowerCase()) return false;
            if (filters.fee && (p.fee_type || '').toLowerCase() !== filters.fee.toLowerCase()) return false;
            if (filters.from && new Date(p.date_paid) < new Date(`${filters.from}T00:00:00`)) return false;
            if (filters.to && new Date(p.date_paid) > new Date(`${filters.to}T23:59:59.999`)) return false;
            return true;
        });
    }
    async function handleExport(format, onlyFiltered) {
        if (exporting || !office) return;
        const approvedCount = list().filter(isApproved).length;
        exporting = true;
        setNotice(onlyFiltered ? `Preparing ${format.toUpperCase()} export for ${filtered().filter(isApproved).length} filtered approved payments…` : `Preparing ${format.toUpperCase()} export for all ${approvedCount} approved payments…`);
        paintExport();
        try {
            const params = new URLSearchParams({ format });
            if (onlyFiltered) {
                if (filters.search) params.set('search', filters.search);
                if (filters.cls) params.set('class', filters.cls);
                if (filters.method) params.set('payment_method', filters.method);
                if (filters.fee) params.set('fee_type', filters.fee);
                if (filters.from) params.set('date_from', filters.from);
                if (filters.to) params.set('date_to', filters.to);
            }
            const response = await fetch(`/admin/payments/export?${params}`, { method: 'GET', credentials: 'same-origin' });
            if (!response.ok) {
                let problem = 'Failed to download payment export';
                try { const json = await response.json(); if (json.error) problem = json.error; } catch { problem = `Server returned HTTP ${response.status}`; }
                throw new Error(problem);
            }
            let filename = `RCCU_Approved_Payments_${new Date().toISOString().slice(0, 10)}.${format}`;
            const match = response.headers.get('Content-Disposition')?.match(/filename=["']?([^"';]+)["']?/);
            if (match?.[1]) filename = match[1];
            const url = URL.createObjectURL(await response.blob());
            const link = el('a', { href: url, download: filename });
            document.body.append(link);
            link.click();
            link.remove();
            URL.revokeObjectURL(url);
            setNotice(`✓ ${filename} successfully downloaded.`);
        } catch (err) {
            setNotice('', err.message);
        }
        exporting = false;
        paintExport();
    }
    function decide(payment, status) {
        setNotice();
        const approving = status === 'approved';
        const slot = place();
        const yes = el('button', { type: 'button', onClick: submitDecision }, 'Confirm decision');
        const no = el('button', { type: 'button', class: 'secondary', onClick: dismiss }, 'Cancel');
        function dismiss() { if (!busy) modal.close(); }
        async function submitDecision() {
            if (busy) return;
            busy = true;
            yes.disabled = no.disabled = true;
            yes.textContent = 'Saving…';
            show(slot);
            try {
                const result = await request(`/payment/${payment.id}/update`, 'PUT', { approval_status: status });
                busy = false;
                modal.close();
                setNotice(result.message || 'Payment approval updated.');
                resource.reload();
            } catch (err) {
                busy = false;
                yes.disabled = no.disabled = false;
                yes.textContent = 'Confirm decision';
                show(slot, ErrorNotice(err.message));
            }
        }
        const modal = Modal({ title: approving ? 'Approve this payment?' : 'Reject this payment?', onClose: dismiss, children: [
            el('p', null, `${payment.student_name} · ${naira(payment.amount_paid)}`),
            el('p', null, approving ? 'This accepts the gateway-confirmed payment into the student’s paid balance and triggers the existing receipt notification workflow.' : 'The transaction remains gateway-confirmed, but will not count as paid. Rejection does not refund the transaction.'),
            slot, el('div', { class: 'actions' }, yes, no)] });
    }
    function paintExport() {
        if (!office) return;
        const approved = list().filter(isApproved).length;
        const eligible = filtered().filter(isApproved).length;
        const off = exporting || approved === 0;
        show(exportHost, el('div', { class: 'export-toolbar' },
            el('div', null, el('h3', { style: { margin: '0 0 6px', color: 'var(--navy)' } }, 'Approved Payments Export'), el('span', { class: 'export-summary-badge' }, `${eligible} of ${approved} approved records eligible for export`)),
            el('div', { class: 'export-toolbar-actions' },
                el('button', { type: 'button', class: 'btn-export-csv', disabled: off, title: 'Download CSV containing filtered approved payments', onClick: () => void handleExport('csv', true) }, '⤓ Export Approved Payments (CSV)'),
                el('button', { type: 'button', class: 'btn-export-zip', disabled: off, title: 'Download ZIP containing approved_payments.csv and student photos', onClick: () => void handleExport('zip', true) }, '⤓ Export Payments with Photos (ZIP)'),
                hasFilters() ? el('button', { type: 'button', class: 'secondary', disabled: off, title: 'Export all approved payments without applying filters', onClick: () => void handleExport('csv', false) }, 'Export All Approved (Unfiltered)') : null)));
    }
    function clearFilters() {
        Object.keys(filters).forEach(key => { filters[key] = ''; });
        searchInput.value = classSelect.value = methodSelect.value = feeSelect.value = fromInput.value = toInput.value = '';
        paintTable();
    }
    function paintTable() {
        show(clearHost, hasFilters() ? el('button', { type: 'button', class: 'secondary', onClick: clearFilters }, 'Clear all filters') : null);
        paintExport();
        const rows = [...filtered()].sort((a, b) => Number(isAwaiting(b)) - Number(isAwaiting(a)) || new Date(b.date_paid).getTime() - new Date(a.date_paid).getTime());
        show(tableHost, ResourceState(resource), resource.data ? Table({
            label: 'Payment history', headers: ['Student / Reg No', 'Amount', 'Date', 'Gateway', 'School approval', 'Reference', 'Actions'],
            rows: rows.map(p => [
                frag(p.student_name, el('br'), p.student_reg_number), naira(p.amount_paid), new Date(p.date_paid).toLocaleDateString(), p.payment_status, p.approval_status, p.payment_reference || 'Not supplied',
                el('div', { class: 'actions' },
                    el('button', { class: 'secondary', type: 'button', onClick: () => openPaymentDetail(p.id) }, 'Details'),
                    isApproved(p) ? el('button', { type: 'button', class: 'secondary', title: 'View or print official payment receipt', onClick: () => openReceipt(p) }, 'Receipt') : null,
                    office && isAwaiting(p) ? frag(
                        el('button', { type: 'button', onClick: () => decide(p, 'approved') }, 'Approve'),
                        el('button', { class: 'secondary', type: 'button', onClick: () => decide(p, 'rejected') }, 'Reject')) : null)]),
        }) : null);
    }
    function fill(select, allLabel, values, current) {
        select.replaceChildren(el('option', { value: '' }, allLabel), ...values.map(value => el('option', { value }, value)));
        select.value = current;
    }
    function paintAll() {
        const all = list();
        refresh.disabled = busy || resource.loading || exporting;
        fill(classSelect, 'All classes', uniqueSorted(all.map(p => p.student_class)), filters.cls);
        fill(methodSelect, 'All methods', uniqueSorted(all.map(p => p.payment_method)), filters.method);
        fill(feeSelect, 'All fee types', uniqueSorted(all.map(p => p.fee_type)), filters.fee);
        show(metricsHost, resource.data ? el('div', { class: 'metric-grid' },
            el('section', { class: 'card' }, el('p', null, 'Approved successful payments'), el('strong', null, naira(all.filter(isApproved).reduce((sum, p) => sum + p.amount_paid, 0)))),
            el('section', { class: 'card' }, el('p', null, 'Awaiting approval'), el('strong', null, all.filter(isAwaiting).length))) : null);
        paintTable();
    }
    show(container, el('div', { class: 'stack' },
        el('p', null, 'Gateway status and school approval are separate. Only successful, approved payments count toward paid fees.'),
        noticeHost, metricsHost, exportHost,
        el('section', { class: 'card' },
            el('div', { class: 'actions', style: { display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '12px' } }, refresh, clearHost),
            el('div', { class: 'filter-controls-grid' },
                Field('Search payments', searchInput), Field('Filter by class', classSelect), Field('Payment method', methodSelect), Field('Fee type', feeSelect), Field('Paid from date', fromInput), Field('Paid to date', toInput)),
            tableHost)));
    paintAll();
}
