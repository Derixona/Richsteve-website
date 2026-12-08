import { passwordRules } from '../static/js/public/parent-registration.js';
import test from 'node:test';
import assert from 'node:assert/strict';
import { firstValidationError, isBeforeToday, isValidEmail, requiredChecks } from '../static/js/public/registration.js';
import { csvCell } from '../static/js/portal/people.js';
import { checkoutURL } from '../static/js/portal/payments.js';
import { nairaInWords, numberToWords } from '../static/js/portal/receipt.js';
import { computeOfficialGrade, subjectPositionLabel } from '../static/js/portal/result-sheet.js';
import { visibleToRole } from '../static/js/portal/noticeboard.js';
import { royaltyPhotoURL } from '../static/js/components/royalty.js';

const complete = () => ({
    fullName: 'Ada', email: 'ada@example.invalid', phoneNumber: '', className: 'Primary 2', admissionType: 'standard', previousSchool: '',
    gender: 'female', dateOfBirth: '2016-02-03', guardianName: 'Grace', guardianEmail: 'grace@example.invalid', guardianPhone: '08012345678',
    smsConsent: false, passportType: 'compliant', uniformReason: '', academicException: false, academicReason: '', hasPhoto: true, hasResult: true,
});

test('a complete application passes', () => {
    assert.equal(firstValidationError(complete()), '');
    assert.equal(requiredChecks(complete()).length, 11);
    assert.ok(requiredChecks(complete()).every(check => check.valid));
});

test('registration requires what the school requires', () => {
    for (const [change, message] of [
        [{ gender: '' }, /gender/], [{ dateOfBirth: '' }, /date of birth/], [{ dateOfBirth: '2999-01-01' }, /before today/],
        [{ phoneNumber: 'abc' }, /valid student phone/], [{ smsConsent: true }, /phone number to receive SMS/],
        [{ guardianName: ' ' }, /full name is required/], [{ guardianEmail: '' }, /email address is required/], [{ guardianEmail: 'no-at' }, /valid parent/], [{ guardianPhone: '' }, /phone number is required/],
        [{ hasPhoto: false }, /passport photograph is required/], [{ passportType: '' }, /confirm whether/], [{ passportType: 'uniform_exception' }, /school uniform/],
        [{ hasResult: false }, /academic result is required/], [{ hasResult: false, academicException: true }, /result is unavailable/],
        [{ fullName: ' ' }, /Incomplete: Full name/], [{ email: 'bad' }, /Incomplete: Email address/], [{ className: '' }, /Incomplete: Class/],
    ]) assert.match(firstValidationError({ ...complete(), ...change }), message, JSON.stringify(change));
});

test('conditional items count only when they apply', () => {
    assert.equal(requiredChecks({ ...complete(), admissionType: 'transfer' }).length, 12);
    assert.equal(firstValidationError({ ...complete(), admissionType: 'transfer' }), 'Please complete all required fields before submitting. Incomplete: Previous school (Progress: 92%)');
    assert.equal(requiredChecks({ ...complete(), passportType: 'uniform_exception', uniformReason: 'waiting' }).length, 12);
    assert.equal(firstValidationError({ ...complete(), hasResult: false, academicException: true, academicReason: 'lost' }), '');
});

test('email and date helpers', () => {
    assert.ok(isValidEmail('a@b.co'));
    for (const value of ['a', 'a@', 'a@b', '@', 'a@b@c.d']) assert.equal(isValidEmail(value), false, value);
    assert.equal(isBeforeToday(''), false);
    assert.equal(isBeforeToday('2000-01-01'), true);
    assert.equal(isBeforeToday(new Date().toISOString().slice(0, 10)), false);
});

test('a spreadsheet cannot run a student name as a formula', () => {
    for (const danger of ['=1+1', '+1', '@cmd', '-1', '\tx']) assert.ok(csvCell(danger).startsWith(`"'`), danger);
    assert.equal(csvCell('Ada "A" Obi'), '"Ada ""A"" Obi"');
    assert.equal(csvCell(null), '""');
});

test('checkout only ever leaves for Paystack over HTTPS', () => {
    assert.equal(checkoutURL('https://checkout.paystack.com/abc'), 'https://checkout.paystack.com/abc');
    for (const bad of ['http://checkout.paystack.com/abc', 'https://evil.test/checkout.paystack.com', 'https://checkout.paystack.com.evil.test/']) assert.throws(() => checkoutURL(bad), /recognized secure checkout/);
});

test('receipt amounts in words', () => {
    assert.equal(numberToWords(0), 'Zero');
    assert.equal(numberToWords(1234), 'One Thousand, Two Hundred and Thirty-Four');
    assert.equal(nairaInWords(50000), 'Fifty Thousand Naira Only');
    assert.equal(nairaInWords(1000.5), 'One Thousand Naira and Fifty Kobo Only');
    assert.equal(nairaInWords(0), 'Zero Naira Only');
});

test('report card grade boundaries', () => {
    for (const [mark, grade] of [[75, 'A'], [74.9, 'B'], [65, 'B'], [55, 'C'], [40, 'D'], [39.9, 'E']]) assert.equal(computeOfficialGrade(mark).grade, grade);
});

test('notices reach only their audience', () => {
    const to = audience => ({ audience });
    assert.ok(visibleToRole(to('all'), 'student'));
    assert.ok(visibleToRole(to('students'), 'student'));
    assert.equal(visibleToRole(to('teachers'), 'student'), false);
    assert.equal(visibleToRole(to('parents'), 'teacher'), false);
    assert.equal(visibleToRole(to('staff'), 'parent'), false);
    assert.ok(visibleToRole(to('staff'), 'admin'), 'the main admin sees every notice');
});

test('an unpublished royalty slot shows no student photograph', () => {
    assert.equal(royaltyPhotoURL(''), '/static/assets/img/royalty-placeholder.svg');
    assert.equal(royaltyPhotoURL('/static/uploads/royalty/a.jpg'), '/api/royalty/photo/a.jpg');
});


test('subject positions format competition ranks and ordinal exceptions', () => {
    for (const [rank, label] of [[1, '1st'], [2, '2nd'], [3, '3rd'], [4, '4th'], [11, '11th'], [12, '12th'], [13, '13th'], [21, '21st'], [22, '22nd'], [23, '23rd'], [111, '111th']]) {
        assert.equal(subjectPositionLabel(rank, 120), `${label} out of 120`);
    }
    for (const [rank, count] of [[0, 0], [undefined, undefined], [null, 30], [-1, 30], [2, 1], [1.5, 30], [1, 1.5]]) {
        assert.equal(subjectPositionLabel(rank, count), '—');
    }
    assert.equal(subjectPositionLabel(1, 1), '1st out of 1');
});


test('parent signup live checklist matches the Unicode server policy', () => {
    for (const password of ['Parent!2026Aa', 'UnicodeÉé9!', ' Upper!9case ']) assert.ok(Object.values(passwordRules(password)).every(Boolean));
    for (const password of ['', 'Ab1!', 'lowercase1!', 'UPPERCASE1!', 'NoNumbers!', 'NoSpecial1', 'Ab1!'.repeat(19)]) assert.ok(!Object.values(passwordRules(password)).every(Boolean), password);
});

test('result overview summarises only the supplied term and handles numeric API strings', async () => {
    const { resultOverview } = await import('../static/js/portal/results.js');
    const records = [{ subject: 'Maths', total_score: '80', grade: 'A' }, { subject: 'Science', total_score: 60, grade: 'C' }];
    assert.deepEqual(resultOverview(records), { total: 140, average: 70, count: 2, best: records[0] });
    assert.deepEqual(resultOverview([]), { total: 0, average: null, count: 0, best: null });
});


test('score inputs reject rather than retain out-of-range typing and paste', async () => {
    const { boundedScoreValue } = await import('../static/js/portal/class-results.js');
    for (const [raw, previous, max, expected] of [
        ['31', '3', 30, '3'], ['31', '', 30, ''], ['30', '3', 30, '30'],
        ['71', '7', 70, '7'], ['70', '', 70, '70'], ['-1', '20', 30, '20'],
        ['abc', '10', 30, '10'], ['', '30', 30, ''], ['0', '', 30, '0'],
        ['29.25', '29', 30, '29.25'], ['1.999', '1.99', 30, '1.99'], ['1e2', '', 30, ''],
    ]) assert.equal(boundedScoreValue(raw, previous, max), expected);
});

test('student-first parent picker searches active accounts without auto-matching children', async () => {
    const { matchingParents } = await import('../static/js/portal/student-parent-link.js');
    const parents = [
        { id: 1, full_name: 'Grace Okoro', email: 'grace@example.invalid', phone_number: '+2348012345678', status: 'active' },
        { id: 2, full_name: 'Grace Okoro', email: 'other@example.invalid', phone_number: '08099990000', status: 'inactive' },
        { id: 3, full_name: 'David Audu', email: '', phone_number: '08088880000', status: 'active' },
        { id: 4, full_name: 'Pending Parent', status: 'pending_activation' },
    ];
    assert.deepEqual(matchingParents(parents, '').map(p => p.id), [1, 3]);
    assert.deepEqual(matchingParents(parents, ' GRACE ').map(p => p.id), [1]);
    assert.deepEqual(matchingParents(parents, '0808888').map(p => p.id), [3]);
    assert.deepEqual(matchingParents(parents, '0801234').map(p => p.id), [1]);
    assert.deepEqual(matchingParents(parents, '+234 801 234').map(p => p.id), [1]);
    assert.deepEqual(matchingParents(parents, 'EXAMPLE.INVALID').map(p => p.id), [1]);
    assert.deepEqual(matchingParents(parents, 'missing'), []);
    assert.equal(parents.length, 4);
});
