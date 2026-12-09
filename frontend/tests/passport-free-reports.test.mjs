import test from 'node:test';
import assert from 'node:assert/strict';
import { OfficialResultSheet } from '../static/js/portal/result-sheet.js';

// Exercise the real shared renderer, including legacy callers that still pass
// an avatar. No DOM package, storage access or real pupil images are needed.
test('official reports never read/render a passport, keep the crest and full student details', t => {
    const originals = { Node: globalThis.Node, document: globalThis.document };
    t.after(() => { for (const [k,v] of Object.entries(originals)) { if (v === undefined) delete globalThis[k]; else globalThis[k] = v; } });
    class FakeNode {
        constructor(tag, text='') { this.tag=tag;this.text=text;this.attrs={};this.children=[];this.style={}; }
        setAttribute(k,v) { this.attrs[k]=String(v); }
        addEventListener() {}
        append(...nodes) { this.children.push(...nodes); }
    }
    globalThis.Node=FakeNode;
    globalThis.document={createElement:t=>new FakeNode(t),createElementNS:(_,t)=>new FakeNode(t),createTextNode:t=>new FakeNode('#text',t)};
    const all = node => [node,...node.children.flatMap(all)];
    const options = {
        studentName:'Sample Pupil',regNumber:'TEST/001',studentClass:'Primary 4',session:'2026/2027',term:'First Term',
        teacherRemark:'Steady progress',adminRemark:'Reviewed by Principal',position:1,classSize:20,
        results:[{subject:'Mathematics',ca_score:25,exam_score:65,total_score:90,grade:'A',remark:'Excellent',subject_position:1,subject_entries:20}],
    };
    Object.defineProperty(options,'avatarUrl',{get(){throw new Error('Report tried to read a legacy passport URL');}});
    for (const showActions of [true,false]) {
        options.showActions=showActions;
        const report=OfficialResultSheet(options), nodes=all(report);
        const images=nodes.filter(n=>n.tag==='img');
        assert.equal(images.length,1);
        assert.equal(images[0].attrs.src,'/static/assets/img/Rcculogo.png');
        assert.equal(images[0].attrs.alt,'Richsteve Academy Crest');
        assert.equal(nodes.some(n=>/sheet-photo-box|student-photo-img|student-photo-placeholder/.test(n.attrs.class||'')),false);
        const text=nodes.map(n=>n.text).join(' ');
        for (const expected of ['Sample Pupil','TEST/001','Primary 4','2026/2027','First Term','Mathematics','90','Steady progress','Reviewed by Principal']) assert.ok(text.includes(expected),expected);
        assert.equal(text.includes('STUDENT PHOTO'),false);
        const meta=nodes.find(n=>n.attrs.class==='sheet-meta-section');
        assert.equal(meta.children.length,1,'metadata should have only a full-width detail grid, no reserved photo slot');
        const frame=nodes.find(n=>n.attrs.class==='sheet-border-frame');
        assert.ok(frame.children.some(n=>n.attrs.class==='sheet-scores-table')||all(frame).some(n=>n.attrs.class==='sheet-scores-table'));
        assert.ok(frame.children.some(n=>n.tag==='footer'));
        assert.equal(nodes.filter(n=>n.tag==='button').length,showActions?2:0);
    }
});
