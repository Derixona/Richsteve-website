import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';
const root = fileURLToPath(new URL('../../../', import.meta.url));
const read = p => readFileSync(join(root, p), 'utf8');
const mapping = read('FIGMA_FRONTEND_MAPPING.md');
test('mapping accounts for every supplied Figma export', () => {
  for (const name of readdirSync(join(root, 'Figma')).filter(n => n.endsWith('.png'))) {
    assert.ok(mapping.includes(name), `Missing design: ${name}`);
  }
});
test('mapping retains every original HTML template', () => {
  function inspect(dir) {
    let entries = [];
    try { entries = readdirSync(join(root, dir), {withFileTypes:true}); } catch { return; }
    for (const entry of entries) {
      const path = `${dir}/${entry.name}`;
      if (entry.isDirectory()) inspect(path);
      else if (entry.name.endsWith('.html')) assert.ok(mapping.includes(path), `Missing template: ${path}`);
    }
  }
  inspect('frontend/templates');
});
test('protected React routes exactly match original page guards and mapping', () => {
  const main = read('backend/main.go');
  const renderer = read('backend/handlers/react_page.go');
  const registered = new Map([...main.matchAll(/(admin|staff|student|parent|teacher)Page\("([^"]+)"/g)].map(m => [m[2],m[1]]));
  // Settings uses the equivalent inline guard rather than the adminPage helper.
  assert.match(main, /r.Handle\("\/admin\/settings", middleware.AuthMiddleWare\(db\)\(middleware.RequireRole\("admin"\)/);
  registered.set('/admin/settings','admin');
  const rendered = new Map([...renderer.matchAll(/"(\/(?:admin|admin-staff|student|teacher|parent)\/[^" ]+)": "([^"]+)"/g)].map(m => [m[1],m[2]]));
  assert.equal(registered.size,40);
  assert.deepEqual([...rendered].sort(),[...registered].sort());
  for (const path of registered.keys()) assert.ok(mapping.includes('`'+path+'`'), `Missing route: ${path}`);
});
