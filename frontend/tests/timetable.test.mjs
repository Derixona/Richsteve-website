import test from 'node:test';
import assert from 'node:assert/strict';
import { lessonSlots, calendarForDisplay } from '../static/js/portal/timetable.js';

test('timetable time rows are chronological, unique and include office-configured breaks', () => {
    const doc = { lessons: [{start:'10:00',end:'10:40'}, {start:'08:00',end:'08:40'}, {start:'08:00',end:'08:40'}], breaks:[{start:'12:00',end:'12:20'}] };
    assert.deepEqual(lessonSlots(doc), [['08:00','08:40'],['10:00','10:40'],['12:00','12:20']]);
    assert.deepEqual(lessonSlots({lessons:[],breaks:[]}), []);
    assert.equal(doc.lessons.length, 3);
});
test('calendar ordering does not mutate its office draft', () => {
    const events = [{title:'Z',start_date:'2026-12-10'},{title:'B',start_date:'2026-12-01'},{title:'A',start_date:'2026-12-01'}];
    assert.deepEqual(calendarForDisplay(events).map(e=>e.title), ['A','B','Z']);
    assert.equal(events[0].title,'Z');
});
