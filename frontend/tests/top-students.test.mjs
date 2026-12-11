import test from 'node:test';
import assert from 'node:assert/strict';
import { rankLabel, studentInitials, topStudentPositions } from '../static/js/portal/top-students.js';

test('class leaders use proper competition-rank labels, including ties', () => {
    for (const [rank, label] of [[1,'1st'],[2,'2nd'],[3,'3rd'],[4,'4th'],[5,'5th'],[11,'11th'],[12,'12th'],[13,'13th'],[21,'21st']]) assert.equal(rankLabel(rank), label);
    for (const rank of [0, -1, NaN, 1.5]) assert.equal(rankLabel(rank), '—');
});
test('leader cards use text initials, never passport images', () => {
    assert.equal(studentInitials(' Ada   Okoro '), 'AO');
    assert.equal(studentInitials('David'), 'D');
    assert.equal(studentInitials('Éne Ọnọ'), 'ÉỌ');
    assert.equal(studentInitials(''), '—');
});
test('sliding positions support short classes, phones and fifth-place ties', () => {
    assert.equal(topStudentPositions(5, 3), 3);
    assert.equal(topStudentPositions(5, 1), 5);
    assert.equal(topStudentPositions(6, 3), 4);
    assert.equal(topStudentPositions(2, 3), 1);
    assert.equal(topStudentPositions(0, 3), 1);
});
