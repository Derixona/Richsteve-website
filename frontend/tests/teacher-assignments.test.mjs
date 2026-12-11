import test from 'node:test';
import assert from 'node:assert/strict';
import { groupTeachingAssignments } from '../static/js/portal/teacher-assignments.js';

test('teaching assignments group subjects under one class heading', () => {
    assert.deepEqual(groupTeachingAssignments([
        { class_id: 1, class_name: 'JSS 1', subject_id: 1, subject_name: 'Mathematics' },
        { class_id: 2, class_name: 'JSS 2', subject_id: 1, subject_name: 'Mathematics' },
        { class_id: 1, class_name: 'JSS 1', subject_id: 2, subject_name: 'English Language' },
    ]), [{ name: 'JSS 1', subjects: ['Mathematics', 'English Language'] }, { name: 'JSS 2', subjects: ['Mathematics'] }]);
});
test('teaching assignments deduplicate exact pairs without merging different classes', () => {
    const row = { class_id: 1, class_name: 'JSS 1', subject_id: 1, subject_name: 'Mathematics' };
    assert.deepEqual(groupTeachingAssignments([row, row, { ...row, class_id: 2, class_name: 'JSS 2' }]), [{ name: 'JSS 1', subjects: ['Mathematics'] }, { name: 'JSS 2', subjects: ['Mathematics'] }]);
});
test('empty, incomplete and legacy assignment records stay safe and readable', () => {
    assert.deepEqual(groupTeachingAssignments(null), []);
    assert.deepEqual(groupTeachingAssignments([]), []);
    assert.deepEqual(groupTeachingAssignments([{ class_name: ' JSS 1 ', subject_name: ' C.R.S. ' }, { class_name: 'JSS 1', subject_name: 'C.R.S.' }, { class_name: '' }, {}]), [{ name: 'JSS 1', subjects: ['C.R.S.'] }]);
    assert.equal(groupTeachingAssignments([{ class_name: '<script>', subject_name: '<img onerror=alert(1)>' }])[0].subjects[0], '<img onerror=alert(1)>');
});
