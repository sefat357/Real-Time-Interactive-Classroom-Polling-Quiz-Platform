const fs = require('fs');
const path = require('path');

function walk(dir) {
  let out = [];
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, ent.name);
    if (ent.isDirectory() && ent.name !== 'vendor' && ent.name !== 'css') {
      out = out.concat(walk(p));
    } else if (ent.isFile() && /\.(html|js)$/.test(ent.name)) {
      out.push(p);
    }
  }
  return out;
}

async function main() {
  const candidates = new Set();
  for (const file of walk('web')) {
    const txt = fs.readFileSync(file, 'utf8');
    for (const m of txt.matchAll(/[A-Za-z0-9_:\-\/\[\].#%]+/g)) {
      candidates.add(m[0]);
    }
  }

  const tw = await import('tailwindcss');
  const compiler = await tw.compile('@import "tailwindcss";', {
    loadStylesheet: async (id, base) => {
      if (id === 'tailwindcss') {
        return {
          path: 'tailwindcss/index.css',
          base: path.resolve('node_modules/tailwindcss'),
          content: fs.readFileSync('node_modules/tailwindcss/index.css', 'utf8'),
        };
      }
      const p = path.resolve(base, id);
      return {
        path: p,
        base: path.dirname(p),
        content: fs.readFileSync(p, 'utf8'),
      };
    },
  });

  const built = compiler.build(Array.from(candidates));
  const extra = `
/* Custom projector & scrollbar enhancements */
body { font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; }
.hidden { display: none !important; }
::-webkit-scrollbar { width: 6px; height: 6px; }
::-webkit-scrollbar-track { background: rgba(15, 23, 42, 0.4); }
::-webkit-scrollbar-thumb { background: rgba(100, 116, 139, 0.5); border-radius: 9999px; }
`;
  fs.writeFileSync('web/css/app.css', built + extra);
  console.log(`Built web/css/app.css (${candidates.size} candidates, ${(built + extra).length} bytes)`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
