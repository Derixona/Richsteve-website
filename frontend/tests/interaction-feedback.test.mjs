import test from 'node:test';
import assert from 'node:assert/strict';
import { portalNavigationTarget, pendingLabel, keepContentVisible, slideIn } from '../static/js/portal/interaction-feedback.js';
import { request } from '../static/js/core/api.js';

const current = 'https://school.invalid/teacher/dashboard';
const anchor = (href, extra = {}) => ({ href, target: '', hasAttribute: () => false, ...extra });
test('navigation feedback only applies to normal same-role links; browser keeps navigation control', () => {
    assert.equal(portalNavigationTarget(anchor('/teacher/dashboard?view=schedule'), current, 'teacher').search, '?view=schedule');
    for (const a of [anchor('https://elsewhere.invalid/teacher/dashboard'), anchor('/admin/dashboard'), anchor('#workspace'), anchor('/teacher/score-entry', { target: '_blank' }), anchor('/teacher/score-entry', { hasAttribute: () => true })])
        assert.equal(portalNavigationTarget(a, current, 'teacher'), null);
    for (const event of [{ctrlKey:true},{metaKey:true},{altKey:true},{shiftKey:true},{button:1},{defaultPrevented:true}])
        assert.equal(portalNavigationTarget(anchor('/teacher/score-entry'),current,'teacher',event),null);
});
test('pending feedback does not claim that a write has succeeded', () => {
    assert.equal(pendingLabel(0,0),'');
    assert.equal(pendingLabel(2,0),'Loading…');
    assert.equal(pendingLabel(2,1),'Saving or processing your action…');
});
test('request lifecycle is balanced on success, errors and abort; no retry or early success', async t => {
    const originals = { document: globalThis.document, CustomEvent: globalThis.CustomEvent, fetch: globalThis.fetch };
    t.after(() => { for (const [k,v] of Object.entries(originals)) { if (v === undefined) delete globalThis[k]; else globalThis[k] = v; } });
    const events = [];
    globalThis.CustomEvent = class { constructor(type,init) { this.type = type; this.detail = init.detail; } };
    globalThis.document = { dispatchEvent: e => events.push(e) };
    let release, calls = 0;
    globalThis.fetch = () => { calls++; return new Promise(resolve => { release = resolve; }); };
    const pending = request('/example', 'POST', { value:'private' });
    assert.deepEqual(events.map(e=>e.type),['rccu:request-start']);
    assert.deepEqual(Object.keys(events[0].detail).sort(),['id','method']);
    release({ok:true,json:async()=>({saved:true})});
    assert.deepEqual(await pending,{saved:true});
    assert.equal(calls,1); assert.equal(events.at(-1).type,'rccu:request-end');
    assert.equal(events[0].detail.id,events[1].detail.id);
    globalThis.fetch = async () => ({ok:false,status:403,json:async()=>({error:'Blocked',code:'FEE_REQUIRED',outstanding:900})});
    await assert.rejects(request('/example','POST',{}), e => e.status===403 && e.code==='FEE_REQUIRED' && e.outstanding===900);
    globalThis.fetch = async () => { throw Object.assign(new Error('Cancelled'),{name:'AbortError'}); };
    await assert.rejects(request('/example'), e => e.name==='AbortError');
    assert.equal(events.filter(e=>e.type.endsWith('start')).length,3);
    assert.equal(events.filter(e=>e.type.endsWith('end')).length,3);
    const count=events.length;
    globalThis.fetch = async()=>({ok:true,json:async()=>({})});
    await request('/academic/current'); await request('/api/notifications');
    assert.equal(events.length,count,'background bell/context refresh should stay visually quiet');
});

test('selected slide timing is 100 ms and reduced motion bypasses it', t => {
    const old=globalThis.window;
    t.after(()=>{if(old===undefined)delete globalThis.window;else globalThis.window=old});
    let reduced=false, calls=0;
    globalThis.window={matchMedia:()=>({matches:reduced})};
    const node={getAnimations:()=>[],animate:(_frames,options)=>{calls++;assert.equal(options.duration,100)}};
    slideIn(node);reduced=true;slideIn(node);assert.equal(calls,1);
});
test('retained view stays read-only during refresh and cleanup is reentrant-safe', t => {
    const oldDocument=globalThis.document, oldNode=globalThis.Node;
    t.after(()=>{if(oldDocument===undefined)delete globalThis.document;else globalThis.document=oldDocument;if(oldNode===undefined)delete globalThis.Node;else globalThis.Node=oldNode});
    class FakeNode {
        constructor(){this.attrs=new Map();this.children=[];this.notes=[];this.inert=false;this.classes=new Set();this.classList={add:c=>this.classes.add(c),remove:c=>this.classes.delete(c)}}
        setAttribute(k,v){this.attrs.set(k,String(v))}
        getAttribute(k){return this.attrs.get(k)??null}
        removeAttribute(k){this.attrs.delete(k)}
        append(...nodes){this.children.push(...nodes)}
        before(note){this.notes.push(note)}
        remove(){this.removed=true}
    }
    globalThis.Node=FakeNode;
    globalThis.document={createElement:()=>new FakeNode(),createTextNode:()=>new FakeNode()};
    const region=new FakeNode();region.append('existing authorized content');
    const first=keepContentVisible(region);
    assert.equal(region.children[0],'existing authorized content');
    assert.equal(region.inert,true);assert.equal(region.getAttribute('aria-busy'),'true');
    const second=keepContentVisible(region);
    assert.equal(region.notes[0].removed,true);
    first();assert.equal(region.inert,true,'an old cleanup must not unlock the current refresh');
    second();second();assert.equal(region.inert,false);assert.equal(region.getAttribute('aria-busy'),null);
    assert.equal(region.classes.has('portal-view-updating'),false);
    assert.equal(region.notes[1].removed,true);
});
