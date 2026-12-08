/**
 * Paying fees and reviewing payments. All amounts come from the server, and a payment
 * counts only after the server verifies it with Paystack and the school approves it:
 * nothing the browser reports can mark a payment successful. The secret key never
 * reaches this code; the browser sees only the one-time access code for its own checkout.
 */
import { el, frag, show, place } from '../core/dom.js';
import { request } from '../core/api.js';
import { createResource, ErrorNotice, Field, humanDate, Modal, money as naira, Notice, ResourceState, Table } from '../core/ui.js';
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

export function mountMakePayment(container, family = {}) {
    const childID = Number(family.SelectedChildID || 0);
    const childName = family.ChildName || '';
    let busy = false, error = '', message = '';
    const noticeHost = contents(), balanceHost = contents();
    const verifyFieldset = el('fieldset', null, Field('Paystack reference', el('input', { name: 'reference', required: true })), el('button', { class: 'secondary', type: 'submit' }, 'Verify payment'));
    const resource = createResource(`/payment/outstanding${childID ? `?child_id=${childID}` : ''}`, paint);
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
    function confirmPay(fee, chargePercent = 0) {
        error = '';
        paintNotices();
        const slot = place();
        const billingEmail = el('input', { type: 'email', autocomplete: 'email', placeholder: 'receipt@example.com' });
        const yes = el('button', { type: 'button', onClick: pay }, 'Continue to Paystack');
        const no = el('button', { type: 'button', class: 'secondary', onClick: dismiss }, 'Cancel');
        function dismiss() { if (!busy) modal.close(); }
        async function pay() {
            if (busy || !billingEmail.reportValidity()) return;
            yes.disabled = no.disabled = true;
            yes.textContent = 'Preparing checkout…';
            show(slot);
            message = 'Preparing secure checkout…';
            paintNotices();
            setBusy(true);
            try {
                const result = await request('/payment/initialize', 'POST', { fee_type: fee.fee_type, ...(childID ? { child_id: childID, billing_email: billingEmail.value.trim() } : {}) });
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
        const charge = Number(fee.charge_amount || 0);
        const payable = Number(fee.payable_total || (Number(fee.outstanding) + charge));
        const modal = Modal({ title: childID ? `Pay for ${childName}?` : 'Continue to Paystack?', onClose: dismiss, children: [
            el('p', null, el('strong', null, fee.fee_type)),
            childID ? el('p', { class: 'notice' }, `Child: ${childName}. This transaction stays assigned to this child even if you later change your selection.`) : null,
            childID ? Field('Receipt email (required if your account has no email)', billingEmail, 'Paystack requires a real email for checkout. If no email is available, contact the office to pay in person.') : null,
            Table({ label: 'Payment breakdown', headers: ['Item', 'Amount'], rows: [
                ['Outstanding fee', naira(fee.outstanding)],
                ...(charge > 0 ? [[`School payment charge (${chargePercent}%)`, naira(charge)]] : []),
                ['Total to pay', naira(payable)],
            ] }),
            charge > 0
                ? el('p', null, 'The school payment charge is the school\'s own charge for paying online. It is separate from Paystack\'s processing fee, which Paystack deducts from what it settles to the school — it is not added twice.')
                : el('p', null, 'No school payment charge applies. You will pay exactly the outstanding fee.'),
            el('p', null, 'The school server calculates this amount again before opening secure checkout, so the total on Paystack\'s page is the total shown here.'),
            slot, el('div', { class: 'actions' }, yes, no)] });
    }
    function paint() {
        const d = resource.data;
        show(balanceHost, ResourceState(resource), d ? frag(
            Notice([`${d.session.name} · ${d.term.name} · ${d.class}`, el('p', null, d.status_text)]),
            el('div', { class: 'metric-grid' }, [['Total due', d.total_due], ['Approved paid', d.total_paid], ['Awaiting approval', d.total_pending_approval], ['Outstanding', d.outstanding]].map(([label, amount]) => el('section', { class: 'card' }, el('p', null, label), el('strong', null, naira(Number(amount)))))),
            el('section', { class: 'card' },
                el('h2', null, 'Current fees'),
                Number(d.payment_charge_percent) > 0 ? el('p', null, `A school payment charge of ${Number(d.payment_charge_percent)}% is added when you pay online. Clicking Pay Now shows the fee, the charge, and the total before checkout.`) : null,
                Table({ label: 'Current fees', headers: ['Fee', 'Due', 'Approved paid', 'Pending approval', 'Outstanding', 'Action'], rows: d.fees.map(f => [
                    f.fee_type, naira(f.amount_due), naira(f.amount_paid), naira(f.pending_approval), naira(f.outstanding),
                    f.pending_approval > 0 ? 'Awaiting school approval' : f.outstanding <= 0 ? 'Paid' : el('button', { type: 'button', disabled: busy, onClick: () => confirmPay(f, Number(d.payment_charge_percent || 0)) }, 'Pay Now')]) }),
                d.total_pending_approval > 0 ? el('p', null, 'Verified payments awaiting school approval do not yet reduce the outstanding balance. Do not pay the same fee again while it is awaiting approval.') : null,
                el('a', { href: childID ? '#family-payment-history' : '/student/payment-history' }, 'View payment history →'))) : null);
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
            Table({ label: 'Payment details', headers: ['Field', 'Value'], rows: [['Record ID', p.id], ...(Number(p.charge_amount) > 0 ? [['Fee amount', naira(p.fee_amount)], ['School payment charge', naira(p.charge_amount)]] : []), ['Amount', naira(p.amount_paid)], ['Date', humanDate(p.date_paid, true)], ['Gateway status', p.payment_status], ['School approval', p.approval_status], ['Method', p.payment_method || 'Not supplied'], ['Reference', p.payment_reference || 'Not supplied by this record'], ['Fee', p.fee_type || 'Not supplied by this record'], ['Approved by', p.approved_by || '—']] }),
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
    const cashButton = office ? el('button', { type: 'button', onClick: () => openCashPayment() }, 'Record cash payment') : null;
    const searchInput = el('input', { type: 'search', placeholder: 'Student name, reg number, reference…', onInput: e => { filters.search = e.target.value; paintTable(); } });
    const classSelect = el('select', { onChange: e => { filters.cls = e.target.value; paintTable(); } });
    const methodSelect = el('select', { onChange: e => { filters.method = e.target.value; paintTable(); } });
    const feeSelect = el('select', { onChange: e => { filters.fee = e.target.value; paintTable(); } });
    const fromInput = el('input', { type: 'date', onChange: e => { filters.from = e.target.value; paintTable(); } });
    const toInput = el('input', { type: 'date', onChange: e => { filters.to = e.target.value; paintTable(); } });
    const resource = createResource(`/payment/all${page.Role === 'parent' && page.SelectedChildID ? `?child_id=${Number(page.SelectedChildID)}` : ''}`, paintAll);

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
            el('p', null, `${payment.student_name} · ${naira(payment.fee_amount ?? payment.amount_paid)}`),
            el('p', null, approving ? 'This accepts the gateway-confirmed payment into the student’s paid balance and triggers the existing receipt notification workflow.' : 'The transaction remains gateway-confirmed, but will not count as paid. Rejection does not refund the transaction.'),
            slot, el('div', { class: 'actions' }, yes, no)] });
    }
    function openCashPayment() {
        const slot = place();
        const regInput = el('input', { name: 'reg_number', required: true, placeholder: 'e.g. RC-001', autocomplete: 'off' });
        const feeSelect = el('select', { name: 'fee_type', disabled: true }, el('option', { value: '' }, 'Look up the student first'));
        const amountInput = el('input', { name: 'amount', type: 'number', min: '0.01', step: '0.01', required: true, placeholder: '0.00' });
        const paidByInput = el('input', { name: 'paid_by', placeholder: 'Name of the person who paid cash' });
        const refInput = el('input', { name: 'reference', placeholder: 'Office receipt no. (optional)' });
        const lookupButton = el('button', { type: 'button', class: 'secondary' }, 'Look up student');
        const studentSummary = place();
        const saveButton = el('button', { type: 'submit', disabled: true }, 'Record cash payment');
        let student = null, fees = [];
        lookupButton.addEventListener('click', async () => {
            const reg = regInput.value.trim();
            if (!reg) { show(slot, ErrorNotice('Enter the student registration number.')); return; }
            lookupButton.disabled = true;
            show(slot);
            try {
                const result = await request(`/payment/student-outstanding?reg_number=${encodeURIComponent(reg)}`);
                student = result.student;
                fees = result.fees || [];
                show(studentSummary, Notice(`${student.full_name} · ${student.reg_number} · ${student.class} (${result.session_name}, ${result.term_name})`));
                const payable = fees.filter(f => f.outstanding > 0);
                feeSelect.replaceChildren(el('option', { value: '' }, payable.length ? 'Select a fee with a balance' : 'No outstanding fees'),
                    ...payable.map(f => el('option', { value: f.fee_type }, `${f.fee_type} — outstanding ${naira(f.outstanding)}`)));
                feeSelect.disabled = payable.length === 0;
                saveButton.disabled = payable.length === 0;
                if (payable.length === 1) { feeSelect.value = payable[0].fee_type; amountInput.value = payable[0].outstanding; }
            } catch (err) {
                student = null;
                show(slot, ErrorNotice(err.message));
            }
            lookupButton.disabled = false;
        });
        feeSelect.addEventListener('change', () => {
            const fee = fees.find(f => f.fee_type === feeSelect.value);
            if (fee) amountInput.value = fee.outstanding;
        });
        let busyCash = false;
        const form = el('form', { onSubmit: async event => {
            event.preventDefault();
            if (busyCash || !student) return;
            const data = new FormData(form);
            const fee = fees.find(f => f.fee_type === String(data.get('fee_type') || ''));
            const amount = Number(data.get('amount') || 0);
            if (!fee) { show(slot, ErrorNotice('Select the fee this cash settles.')); return; }
            if (!(amount > 0) || amount > fee.outstanding + 0.005) { show(slot, ErrorNotice(`Enter an amount between ${naira(0.01)} and the outstanding ${naira(fee.outstanding)}.`)); return; }
            busyCash = true;
            saveButton.disabled = true;
            saveButton.textContent = 'Recording…';
            show(slot);
            try {
                const result = await request('/payment/cash', 'POST', {
                    student_id: student.id,
                    fee_type: fee.fee_type,
                    amount,
                    paid_by: String(data.get('paid_by') || '').trim(),
                    reference: String(data.get('reference') || '').trim(),
                });
                modal.close();
                setNotice(result.message || 'Cash payment recorded.');
                resource.reload();
            } catch (err) {
                show(slot, ErrorNotice(err.message));
            }
            busyCash = false;
            saveButton.disabled = false;
            saveButton.textContent = 'Record cash payment';
        } }, el('fieldset', null,
            Field('Student registration number', frag(regInput, ' ', lookupButton)),
            studentSummary,
            Field('Fee to settle', feeSelect),
            Field('Amount received in cash (NGN)', amountInput, 'No more than the outstanding balance. Part-payments are allowed.'),
            Field('Paid by (optional)', paidByInput),
            Field('Office receipt number (optional)', refInput),
            saveButton));
        const modal = Modal({ title: 'Record cash payment', onClose: () => modal.close(), children: [el('p', null, 'For a family that paid at the office. Recording settles the fee immediately and sends the usual payment summary email.'), slot, form] });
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
                frag(p.student_name, el('br'), p.student_reg_number), frag(naira(p.fee_amount ?? p.amount_paid), (p.charge_amount || 0) > 0 ? frag(el('br'), el('small', null, `+ ${naira(p.charge_amount)} charge`)) : null), humanDate(p.date_paid), p.payment_status, p.approval_status, p.payment_reference || 'Not supplied',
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
            el('section', { class: 'card' }, el('p', null, 'Approved fees collected (school charge excluded)'), el('strong', null, naira(all.filter(isApproved).reduce((sum, p) => sum + (p.fee_amount ?? p.amount_paid), 0)))),
            el('section', { class: 'card' }, el('p', null, 'Awaiting approval'), el('strong', null, all.filter(isAwaiting).length))) : null);
        paintTable();
    }
    show(container, el('div', { class: 'stack' },
        el('p', null, 'Gateway status and school approval are separate. Only successful, approved payments count toward paid fees.'),
        noticeHost, metricsHost, exportHost,
        el('section', { class: 'card' },
            el('div', { class: 'actions', style: { display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '12px' } }, frag(refresh, ' ', cashButton), clearHost),
            el('div', { class: 'filter-controls-grid' },
                Field('Search payments', searchInput), Field('Filter by class', classSelect), Field('Payment method', methodSelect), Field('Fee type', feeSelect), Field('Paid from date', fromInput), Field('Paid to date', toInput)),
            tableHost)));
    paintAll();
}
