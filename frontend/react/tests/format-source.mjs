// Repository-local formatter using the TypeScript toolchain already required
// for the build. No extra runtime or formatting dependency is introduced.
import ts from 'typescript';
import {readdir,readFile,writeFile} from 'node:fs/promises';
const base=new URL('../src/',import.meta.url);
for(const name of await readdir(base)){
 if(!/\.tsx?$/.test(name))continue;
 const url=new URL(name,base),source=await readFile(url,'utf8');
 const file=ts.createSourceFile(name,source,ts.ScriptTarget.Latest,true,name.endsWith('.tsx')?ts.ScriptKind.TSX:ts.ScriptKind.TS);
 await writeFile(url,ts.createPrinter({newLine:ts.NewLineKind.LineFeed}).printFile(file));
}
