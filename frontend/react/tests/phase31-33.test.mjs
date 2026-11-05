import test from 'node:test';
import assert from 'node:assert';
import fs from 'node:fs';
import path from 'node:path';

const read = rel => fs.readFileSync(path.resolve(process.cwd(), rel), 'utf8');

test('RSA-011: password recovery replaces the personal mailbox', () => {
    const forms = read('src/forms.tsx');
    assert.ok(!forms.includes('gmail.com'), 'no personal mailbox on the login page');
    assert.ok(forms.includes("href('/forgot-password')"), 'the link goes to the recovery page');
    const recovery = read('src/PasswordRecovery.tsx');
    assert.ok(recovery.includes("'/password/forgot'") && recovery.includes("'/password/reset'"));
    const main = read('src/main.tsx');
    assert.ok(main.includes("case '/forgot-password':") && main.includes("case '/reset-password':"));
});

test('Phase 31.34: activation, queue, consent and configurable contact', () => {
    const recovery = read('src/PasswordRecovery.tsx');
    assert.ok(recovery.includes("'/account/activate'"));
    assert.ok(read('src/main.tsx').includes("case '/activate':"));
    const managers = read('src/ContentManagers.tsx');
    assert.ok(managers.includes('export function NotificationQueue'));
    assert.ok(managers.includes('is_published: false'), 'a royalty form starts as a draft');
    assert.ok(managers.includes('name="consent_confirmed"') && managers.includes('consent_confirmed: e.target.checked'), 'publishing requires a consent confirmation');
    assert.ok(managers.includes('/unpublish'), 'a published record can be withdrawn');
    for (const file of ['src/main.tsx', 'src/components.tsx', 'src/PublicPages.tsx', 'src/forms.tsx']) {
        assert.ok(!read(file).includes('gmail.com'), `${file} must use the configured contact address`);
    }
    const people = read('src/people.tsx');
    assert.ok(people.includes("'/parent/register'"), 'the office can create a parent account from the admission record');
    assert.ok(people.includes('GuardianAccountAction'), 'and it lives on the student record, not on Onboard (Phase 31.11)');
    assert.ok(!/name="password"/.test(people), 'the office does not choose anyone a password');
});

test('RSA-009: the client minimum matches the server', () => {
    const modal = read('src/StudentFirstLoginModal.tsx');
    assert.ok(modal.includes('minLength={8}') && !modal.includes('minLength={6}'));
    assert.ok(!read('src/portal.tsx').includes('At least 6 characters'));
});

test('RSA-014: unpublished royalty panels show no student photograph', () => {
    const royalty = read('src/RoyaltyShowcase.tsx');
    assert.ok(!royalty.includes('sudent_Pratical'), 'no student photograph in the placeholder');
    assert.ok(royalty.includes('royalty-placeholder.svg'));
    assert.ok(fs.existsSync(path.resolve(process.cwd(), '../static/assets/img/royalty-placeholder.svg')));
    assert.ok(royalty.includes('onError={showPlaceholderInstead}'), 'a missing photograph falls back safely');
    const managers = read('src/ContentManagers.tsx');
    assert.ok(managers.includes('type="file"') && managers.includes('/api/royalty/photo'), 'winner photographs are uploaded, not typed');
    assert.ok(!managers.includes('Network error saving'), 'failures show the server message');
});

test('RSA-003: the reviewer opens documents through the guarded route', () => {
    const office = read('src/office.tsx');
    assert.ok(office.includes('href={decision.student.DocumentURL}'));
    assert.ok(!office.includes('href={decision.student.AcademicResultPath}'), 'the stored path is not linked');
    assert.ok(office.includes('/registration/undelivered') && office.includes('resend-credentials'), 'failed deliveries are visible and retryable');
    const forms = read('src/forms.tsx');
    assert.ok(forms.includes('submitWithProgress') && forms.includes('<progress'), 'upload progress is shown');
    assert.ok(!forms.includes('10 * 1024 * 1024'), 'the form does not accept what the server will refuse');
    assert.ok(!forms.includes('does not confirm photo storage'), 'the old disclaimer is gone with the behaviour');
});

test('RSA-013: the gallery reads managed photographs and keeps a fallback', () => {
    const coverflow = read('src/GalleryCoverflow.tsx');
    assert.ok(coverflow.includes("fetch('/api/gallery'"));
    assert.ok(coverflow.includes('DEFAULT_GALLERY_ITEMS'), 'bundled images remain the fallback');
});

test('RSA-019 and RSA-020: no hidden gallery; the portal is split out', () => {
    const main = read('src/main.tsx');
    assert.ok(!main.includes("display: 'none' }}><CurvedGallery"));
    assert.ok(main.includes("lazy(() => import('./portal')"));
    assert.ok(!/^import \{ Portal \}/m.test(main), 'the portal is not in the first download');
});
