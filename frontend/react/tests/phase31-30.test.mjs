import test from 'node:test';
import assert from 'node:assert';
import fs from 'node:fs';
import path from 'node:path';

function read(rel) {
    return fs.readFileSync(path.resolve(process.cwd(), rel), 'utf8');
}

test('Phase 31.30: StudentCard Component hierarchy and mandatory order', () => {
    const peopleSrc = read('src/people.tsx');

    // 1. Export StudentCard
    assert.ok(peopleSrc.includes('export function StudentCard'), 'StudentCard is exported from people.tsx');

    // 2. Strict order of information:
    // (1) Passport photograph
    // (2) Full student name
    // (3) Class and status
    // (4) Registration number
    // (5) View Details button
    const cardMatch = peopleSrc.match(/export function StudentCard[\s\S]*?return \([\s\S]*?<article className="student-card"[\s\S]*?<\/article>/);
    assert.ok(cardMatch, 'Found StudentCard JSX render block');
    const cardJsx = cardMatch[0];

    const passportIdx = cardJsx.indexOf('student-card-passport-wrap');
    const nameIdx = cardJsx.indexOf('student-card-name');
    const classStatusIdx = cardJsx.indexOf('student-card-class-status');
    const regIdx = cardJsx.indexOf('student-card-reg');
    const btnIdx = cardJsx.indexOf('student-card-btn');

    assert.ok(passportIdx !== -1, 'Passport wrap exists on StudentCard');
    assert.ok(nameIdx !== -1, 'Student name exists on StudentCard');
    assert.ok(classStatusIdx !== -1, 'Class and status exist on StudentCard');
    assert.ok(regIdx !== -1, 'Registration number exists on StudentCard');
    assert.ok(btnIdx !== -1, 'View Details button exists on StudentCard');

    assert.ok(passportIdx < nameIdx, 'Passport is above student name');
    assert.ok(nameIdx < classStatusIdx, 'Student name is above class & status');
    assert.ok(classStatusIdx < regIdx, 'Class & status is above registration number');
    assert.ok(regIdx < btnIdx, 'Registration number is above View Details button');

    // 3. Administrative actions and private contacts MUST NOT appear on card
    assert.ok(!cardJsx.includes('Record Departure'), 'Record Departure must not appear on StudentCard');
    assert.ok(!cardJsx.includes('Record departure'), 'Record departure must not appear on StudentCard');
    assert.ok(!cardJsx.includes('Remove'), 'Remove must not appear on StudentCard');
    assert.ok(!cardJsx.includes('student.email'), 'Student email must not appear on StudentCard');
    assert.ok(!cardJsx.includes('student.phone_number'), 'Student phone must not appear on StudentCard');
});

test('Phase 31.30: Student Directory active component replaces table with card grid', () => {
    const peopleSrc = read('src/people.tsx');

    // 1. Active component rendered at /admin/students is Directory kind="student"
    assert.ok(peopleSrc.includes('kind === \'student\' ?'), 'Directory handles kind === "student" branch');
    assert.ok(peopleSrc.includes('className="student-card-grid"'), 'Directory renders student-card-grid for students');
    assert.ok(peopleSrc.includes('<StudentCard'), 'Directory renders StudentCard component');

    // 2. Table presentation completely removed for students
    const directoryBodyMatch = peopleSrc.match(/export function Directory[\s\S]*?return \([\s\S]*?<\/div>\s*\);/);
    assert.ok(directoryBodyMatch, 'Found Directory function');
    const directoryJsx = directoryBodyMatch[0];

    // Verify when kind === 'student', it does NOT render Table
    assert.ok(!directoryJsx.includes("label=\"student directory\""), 'Obsolete student directory Table is removed');

    // 3. Controls preserved above grid
    assert.ok(directoryJsx.includes('onClick={resource.reload}'), 'Refresh button preserved');
    assert.ok(directoryJsx.includes('onClick={exportStudents}'), 'Export CSV button preserved');
    assert.ok(directoryJsx.includes('placeholder={kind === \'student\' ? \'Name or registration number\''), 'Search directory input preserved');
    assert.ok(directoryJsx.includes('Filter by class'), 'Filter by class dropdown preserved');
});

test('Phase 31.30: Student Details modal exposes administrative actions and full profile', () => {
    const peopleSrc = read('src/people.tsx');

    // 1. StudentHistory component
    assert.ok(peopleSrc.includes('export function StudentHistory'), 'StudentHistory component exported');

    // 2. Contains A: Student Information
    assert.ok(peopleSrc.includes('student-history-profile-header'), 'Header card contains student avatar and bio');
    assert.ok(peopleSrc.includes('student-modal-avatar'), 'Modal renders student passport');

    // 3. Contains B: Parent/Guardian Information
    assert.ok(peopleSrc.includes('Parent &amp; Guardian Information'), 'Modal displays parent & guardian section');
    assert.ok(peopleSrc.includes('guardian_name'), 'Displays guardian name');
    assert.ok(peopleSrc.includes('guardian_relationship'), 'Displays guardian relationship');
    assert.ok(peopleSrc.includes('guardian_phone'), 'Displays guardian phone');
    assert.ok(peopleSrc.includes('guardian_email'), 'Displays guardian email');

    // 4. Contains C: Admission Documents
    assert.ok(peopleSrc.includes('Admission Documents &amp; Verification'), 'Modal displays admission documents section');

    // 5. Contains D: Academic Information
    assert.ok(peopleSrc.includes('Academic History'), 'Modal displays academic promotion history');
    assert.ok(peopleSrc.includes('Published Results'), 'Modal displays published results');

    // 6. Contains E: Administrative Actions ONLY inside modal
    assert.ok(peopleSrc.includes('student-modal-admin-actions'), 'Administrative actions container exists in modal');
    assert.ok(peopleSrc.includes('Record Departure'), 'Record Departure exists inside details modal');
    assert.ok(peopleSrc.includes('Remove Student'), 'Remove Student exists inside details modal');
});

test('Phase 31.30: CSS Grid Responsive & Design System Requirements', () => {
    const cssSrc = read('src/styles.css');

    // 1. Grid definition
    assert.ok(cssSrc.includes('.student-card-grid {'), 'student-card-grid class exists');
    assert.ok(cssSrc.includes('grid-template-columns: repeat(auto-fill, minmax(min(100%, 250px), 1fr))'), 'Responsive auto-fill grid definition');

    // 2. Card styling & Passport dimensions
    assert.ok(cssSrc.includes('.student-card {'), 'student-card class exists');
    assert.ok(cssSrc.includes('.student-card-passport-wrap {'), 'Passport wrap class exists');
    assert.ok(cssSrc.includes('width: 108px !important;'), 'Portrait passport width');
    assert.ok(cssSrc.includes('height: 128px !important;'), 'Portrait passport height');
    assert.ok(cssSrc.includes('object-fit: cover !important;'), 'Passport prevents image distortion');

    // 3. Mobile single-column collapse
    assert.ok(cssSrc.includes('@media (max-width: 540px)'), 'Mobile responsive breakpoint');
    assert.ok(cssSrc.includes('.student-card-grid {\n    grid-template-columns: 1fr !important;\n  }'), 'Collapses to single column on mobile');

    // 4. Dark theme support
    assert.ok(cssSrc.includes('[data-theme="dark"] .student-card {'), 'Dark mode student card styles');
    assert.ok(cssSrc.includes('[data-theme="dark"] .student-card-name {'), 'Dark mode student card name');
});

