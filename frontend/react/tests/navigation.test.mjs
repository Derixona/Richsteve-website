import test from 'node:test';
import assert from 'node:assert/strict';
import ts from 'typescript';
import {readFile} from 'node:fs/promises';
const source=await readFile(new URL('../src/types.ts',import.meta.url),'utf8');
const js=ts.transpileModule(source,{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022}}).outputText;
globalThis.document={getElementById:()=>({textContent:'{}'})};
const {href}=await import('data:text/javascript;base64,'+Buffer.from(js).toString('base64'));
delete globalThis.document;
test('parent registration preserves category and clean URL',()=>{
 const url=new URL(href('/admin/registration?category=parent'),'https://school.test');
 assert.equal(url.pathname,'/admin/registration');
 assert.equal(url.searchParams.get('category'),'parent');
 assert.equal(url.searchParams.has('ui'),false);
});
test('home anchors and existing query selectors survive React navigation',()=>{
 assert.equal(href('/#apply'),'/#apply');
 assert.equal(href('/admin/dashboard?ui=legacy'),'/admin/dashboard');
});
