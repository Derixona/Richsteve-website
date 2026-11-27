// Rules that hold across every file the browser receives.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync, statSync, existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const frontend = fileURLToPath(new URL('../', import.meta.url));
const walk = dir => readdirSync(dir).flatMap(name => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
});
const scripts = walk(join(frontend, 'static/js')).filter(p => p.endsWith('.js'));
const templates = walk(join(frontend, 'templates')).filter(p => p.endsWith('.html'));
const shipped = [...scripts, ...templates];
const read = p => readFileSync(p, 'utf8');

test('no framework or build step is needed', () => {
    for (const file of shipped) {
        const text = read(file);
        assert.doesNotMatch(text, /from ['"](react|react-dom|vue|svelte|@angular)/, file);
        assert.doesNotMatch(text, /\/static\/react\//, file);
        assert.doesNotMatch(text, /\bJSX\b|className=/, file);
    }
});

test('every relative import resolves to a real file', () => {
    for (const file of scripts) {
        for (const match of read(file).matchAll(/(?:from\s+|import\()\s*'(\.[^']+)'/g)) {
            assert.ok(existsSync(join(dirname(file), match[1])), `${file} imports missing ${match[1]}`);
        }
    }
});

test('no secret, and no credential kept in browser storage', () => {
    for (const file of shipped) {
        const text = read(file);
        assert.doesNotMatch(text, /PAYSTACK_SECRET|CLOUDINARY_API_SECRET|BREVO_API_KEY|JWT_SECRET|sk_(test|live)_/, file);
        assert.doesNotMatch(text, /(localStorage|sessionStorage)\.setItem\(\s*['"](token|role|password)/, file);
    }
});

test('browser storage holds only the theme preference', () => {
    for (const file of shipped) {
        for (const match of read(file).matchAll(/(?:localStorage|sessionStorage)\.setItem\(\s*([^,]+),/g)) {
            assert.ok(['KEY', 'LEGACY'].includes(match[1].trim()), `${file} stores ${match[1]}`);
        }
    }
});

test('data can never become markup', () => {
    for (const file of scripts) {
        const text = read(file);
        assert.doesNotMatch(text, /\beval\(|new Function\(|document\.write|insertAdjacentHTML|outerHTML/, file);
        for (const match of text.matchAll(/\.innerHTML\s*=\s*([^;]+);/g)) {
            assert.match(match[1], /^visible \? EYE_OFF : EYE$/, `${file} sets innerHTML from ${match[1]}`);
        }
    }
    for (const file of templates) {
        assert.doesNotMatch(read(file), /safeHTML|\| *html\b|template\.HTML/, file);
    }
});

test('no inline event handlers, which the content security policy would block', () => {
    for (const file of templates) assert.doesNotMatch(read(file), /\son[a-z]+\s*=\s*["']/i, file);
});

test('a payment is never marked successful by the browser', () => {
    const payments = read(join(frontend, 'static/js/portal/payments.js'));
    assert.match(payments, /\/payment\/verify\?reference=/);
    assert.doesNotMatch(payments, /payment_status\s*[:=]\s*['"]success['"]/);
    assert.match(payments, /approval_status: status/, 'approval goes to the server');
});

test('there is exactly one inline script, the one the policy allows', () => {
    for (const file of templates) {
        const inline = [...read(file).matchAll(/<script(?![^>]*(\bsrc=|application\/json))[^>]*>/g)];
        assert.equal(inline.length, file.endsWith('layouts/base.html') ? 1 : 0, file);
    }
});

test('every image a template names exists', () => {
    for (const file of templates) {
        for (const match of read(file).matchAll(/\/static\/assets\/img\/([\w.-]+)/g)) {
            assert.ok(existsSync(join(frontend, 'static/assets/img', match[1])), `${file}: ${match[1]}`);
        }
    }
});

test('every sensitive form explicitly declares method="post" and an action attribute (BUG-001)', () => {
    let formCount = 0;
    for (const file of templates) {
        const text = read(file);
        for (const match of text.matchAll(/<form\b([^>]*)>/gi)) {
            formCount++;
            const attrs = match[1];
            assert.match(attrs, /\bmethod\s*=\s*["']post["']/i, `${file}: <form> missing method="post"`);
            assert.match(attrs, /\baction\s*=\s*["'][^"']+["']/i, `${file}: <form> missing action attribute`);
        }
    }
    assert.ok(formCount >= 6, `expected at least 6 forms across templates, found ${formCount}`);
});

test('javascript-dependent forms have initially disabled submit buttons', () => {
    const jsDependent = ['login.html', 'forgot-password.html', 'reset-password.html', 'activate.html', 'apply.html'];
    for (const file of templates) {
        if (!jsDependent.some(name => file.endsWith(name))) continue;
        const text = read(file);
        const submitBtn = text.match(/<button\b([^>]*\btype\s*=\s*["']submit["'][^>]*)>/i);
        assert.ok(submitBtn, `${file} missing submit button`);
        assert.match(submitBtn[1], /\bdisabled\b/i, `${file}: submit button must be disabled until script initializes`);
    }
});

test('upload components do not nest interactive elements and declare accessible labels (BUG-003)', () => {
    const fileUploadSrc = read(join(frontend, 'static/js/components/file-upload.js'));
    assert.doesNotMatch(fileUploadSrc, /class:\s*['"]upload-dropzone['"][^}]*role:\s*['"]button['"]/, 'upload-dropzone must not declare role="button" when containing interactive buttons');
    assert.doesNotMatch(fileUploadSrc, /class:\s*['"]upload-dropzone['"][^}]*tabindex:\s*0/, 'upload-dropzone must not declare tabindex="0"');
    assert.match(fileUploadSrc, /el\('label',\s*\{\s*for:\s*id/);
    assert.match(fileUploadSrc, /el\('button',\s*\{\s*type:\s*['"]button['"],\s*class:\s*['"]upload-browse-btn['"]/);
});
