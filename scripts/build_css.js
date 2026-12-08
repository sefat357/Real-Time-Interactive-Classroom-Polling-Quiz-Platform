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

const THEME_CSS = `
/* Matte Black + Signal Orange Design System */
:root {
  color-scheme: dark;
  --ui-canvas: #0A0A0A;
  --ui-surface: #141414;
  --ui-surface-2: #1A1A1A;
  --ui-surface-3: #1F1F1F;
  --ui-border: #262626;
  --ui-border-hover: #3A3A3A;
  --ui-text: #FAFAFA;
  --ui-text-secondary: #A3A3A3;
  --ui-text-muted: #737373;
  --ui-accent: #F97316;
  --ui-accent-hover: #EA580C;
  --ui-accent-tint: rgba(249, 115, 22, 0.10);
  --ui-green: #22C55E;
  --ui-red: #EF4444;
  --ui-zinc: #27272A;
}

body {
  background-color: var(--ui-canvas);
  color: var(--ui-text);
  font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
}

.hidden { display: none !important; }
.tabular-nums { font-variant-numeric: tabular-nums; }

.ui-canvas { background-color: #0A0A0A; color: #FAFAFA; }
.ui-nav { background-color: #141414; border-bottom: 1px solid #262626; }
.ui-card { background-color: #141414; border: 1px solid #262626; border-radius: 10px; }
.ui-card-interactive {
  background-color: #141414;
  border: 1px solid #262626;
  border-radius: 10px;
  transition: border-color 150ms ease;
}
.ui-card-interactive:hover { border-color: #3A3A3A; }
.ui-panel { background-color: #1A1A1A; border: 1px solid #262626; border-radius: 8px; }
.ui-well { background-color: #0F0F0F; border: 1px solid #262626; border-radius: 8px; }
.ui-dashed { background-color: #141414; border: 1px dashed #303030; border-radius: 10px; }
.ui-modal-backdrop { background-color: rgba(10, 10, 10, 0.86); }
.ui-modal { background-color: #141414; border: 1px solid #303030; border-radius: 10px; }

.ui-logo-mark { background-color: #F97316; color: #0A0A0A; border-radius: 8px; }

.ui-input {
  background-color: #0A0A0A;
  border: 1px solid #262626;
  border-radius: 8px;
  color: #FAFAFA;
  transition: border-color 150ms ease;
}
.ui-input::placeholder { color: #737373; }
.ui-input:hover { border-color: #3A3A3A; }
.ui-input:focus, .ui-input:focus-visible {
  outline: 2px solid #F97316;
  outline-offset: -1px;
  border-color: #F97316;
}

.ui-select {
  background-color: #1A1A1A;
  border: 1px solid #303030;
  border-radius: 6px;
  color: #FAFAFA;
}
.ui-select:focus, .ui-select:focus-visible {
  outline: 2px solid #F97316;
  outline-offset: -1px;
  border-color: #F97316;
}

.ui-btn-primary {
  background-color: #F97316;
  border: 1px solid #F97316;
  border-radius: 8px;
  color: #0A0A0A;
  font-weight: 700;
  transition: background-color 150ms ease, border-color 150ms ease;
}
.ui-btn-primary:hover:not(:disabled) {
  background-color: #EA580C;
  border-color: #EA580C;
}
.ui-btn-primary:disabled {
  background-color: #1F1F1F;
  border-color: #262626;
  color: #737373;
  cursor: not-allowed;
}
.ui-btn-primary:focus-visible {
  outline: 2px solid #F97316;
  outline-offset: 2px;
}

.ui-btn-secondary {
  background-color: #1F1F1F;
  border: 1px solid #303030;
  border-radius: 8px;
  color: #F5F5F5;
  transition: background-color 150ms ease, border-color 150ms ease;
}
.ui-btn-secondary:hover:not(:disabled) {
  background-color: #2A2A2A;
  border-color: #3A3A3A;
}
.ui-btn-secondary:disabled { opacity: 0.5; cursor: not-allowed; }
.ui-btn-secondary:focus-visible {
  outline: 2px solid #F97316;
  outline-offset: 2px;
}

.ui-btn-accent-soft {
  background-color: rgba(249, 115, 22, 0.10);
  border: 1px solid rgba(249, 115, 22, 0.40);
  border-radius: 8px;
  color: #F97316;
  transition: background-color 150ms ease, border-color 150ms ease;
}
.ui-btn-accent-soft:hover:not(:disabled) {
  background-color: rgba(249, 115, 22, 0.18);
  border-color: #F97316;
}
.ui-btn-accent-soft:disabled { opacity: 0.5; cursor: not-allowed; }

.ui-btn-danger {
  background-color: #EF4444;
  border: 1px solid #EF4444;
  border-radius: 8px;
  color: #FAFAFA;
  font-weight: 700;
  transition: background-color 150ms ease;
}
.ui-btn-danger:hover:not(:disabled) {
  background-color: #DC2626;
  border-color: #DC2626;
}

.ui-btn-danger-soft {
  background-color: rgba(239, 68, 68, 0.10);
  border: 1px solid rgba(239, 68, 68, 0.35);
  border-radius: 8px;
  color: #EF4444;
  transition: background-color 150ms ease;
}
.ui-btn-danger-soft:hover:not(:disabled) {
  background-color: rgba(239, 68, 68, 0.18);
}

.ui-btn-success-soft {
  background-color: rgba(34, 197, 94, 0.10);
  border: 1px solid rgba(34, 197, 94, 0.35);
  border-radius: 8px;
  color: #22C55E;
  transition: background-color 150ms ease;
}
.ui-btn-success-soft:hover:not(:disabled) {
  background-color: rgba(34, 197, 94, 0.18);
}

.ui-tab-group { background-color: #0A0A0A; border: 1px solid #262626; border-radius: 8px; padding: 4px; }
.ui-tab-active { background-color: #F97316; color: #0A0A0A; border-radius: 6px; font-weight: 700; }
.ui-tab-idle { background-color: transparent; color: #A3A3A3; border-radius: 6px; font-weight: 600; transition: color 150ms ease; }
.ui-tab-idle:hover { color: #FAFAFA; }

.ui-badge-accent { background-color: rgba(249, 115, 22, 0.10); border: 1px solid rgba(249, 115, 22, 0.35); color: #F97316; border-radius: 6px; }
.ui-badge-neutral { background-color: #27272A; border: 1px solid #3A3A3A; color: #FAFAFA; border-radius: 6px; }
.ui-badge-success { background-color: rgba(34, 197, 94, 0.12); border: 1px solid rgba(34, 197, 94, 0.35); color: #22C55E; border-radius: 6px; }
.ui-badge-danger { background-color: rgba(239, 68, 68, 0.12); border: 1px solid rgba(239, 68, 68, 0.35); color: #EF4444; border-radius: 6px; }

.ui-banner-error { background-color: rgba(239, 68, 68, 0.10); border: 1px solid rgba(239, 68, 68, 0.35); color: #FCA5A5; border-radius: 8px; }
.ui-banner-success { background-color: rgba(34, 197, 94, 0.10); border: 1px solid rgba(34, 197, 94, 0.35); color: #86EFAC; border-radius: 8px; }
.ui-banner-accent { background-color: rgba(249, 115, 22, 0.10); border: 1px solid rgba(249, 115, 22, 0.35); color: #FDBA74; border-radius: 8px; }

.ui-text-primary { color: #FAFAFA; }
.ui-text-secondary { color: #A3A3A3; }
.ui-text-muted { color: #737373; }
.ui-text-accent { color: #F97316; }
.ui-text-success { color: #22C55E; }
.ui-text-danger { color: #EF4444; }
.ui-link-accent { color: #F97316; transition: color 150ms ease; }
.ui-link-accent:hover { color: #FB923C; }

.ui-border-t { border-top: 1px solid #262626; }
.ui-border-b { border-bottom: 1px solid #262626; }
.ui-row-hover:hover { background-color: #1A1A1A; }

.ui-dot-live { background-color: #22C55E; }
.ui-dot-warn { background-color: #F97316; }
.ui-dot-muted { background-color: #737373; }

.ui-timer-track { background-color: #262626; border-radius: 9999px; overflow: hidden; }
.ui-timer-fill { background-color: #F97316; transition: width 300ms linear; }
.ui-timer-fill-danger { background-color: #EF4444; transition: width 300ms linear; }

.ui-role-card-active { background-color: rgba(249, 115, 22, 0.10); border: 1px solid #F97316; border-radius: 8px; }
.ui-role-card-idle { background-color: #1A1A1A; border: 1px solid #262626; border-radius: 8px; transition: border-color 150ms ease; }
.ui-role-card-idle:hover { border-color: #3A3A3A; }

.ui-option-card {
  background-color: #161616;
  border: 1px solid #2A2A2A;
  border-radius: 8px;
  color: #FAFAFA;
  transition: border-color 150ms ease, background-color 150ms ease;
}
.ui-option-card:hover:not(:disabled) { border-color: #F97316; }
.ui-option-card-selected { background-color: rgba(249, 115, 22, 0.10); border: 1px solid #F97316; border-radius: 8px; color: #FAFAFA; }
.ui-option-card-correct { background-color: rgba(34, 197, 94, 0.12); border: 1px solid #22C55E; border-radius: 8px; color: #FAFAFA; }
.ui-option-card-wrong { background-color: rgba(239, 68, 68, 0.12); border: 1px solid #EF4444; border-radius: 8px; color: #FAFAFA; }
.ui-option-card-muted { background-color: #121212; border: 1px solid #262626; border-radius: 8px; color: #737373; opacity: 0.72; }

.ui-option-key { background-color: #1F1F1F; border: 1px solid #303030; border-radius: 6px; color: #FAFAFA; }
.ui-option-key-selected { background-color: #F97316; border: 1px solid #F97316; border-radius: 6px; color: #0A0A0A; }
.ui-option-key-correct { background-color: #22C55E; border: 1px solid #22C55E; border-radius: 6px; color: #0A0A0A; }
.ui-option-key-wrong { background-color: #EF4444; border: 1px solid #EF4444; border-radius: 6px; color: #FAFAFA; }

.ui-radio-accent { accent-color: #F97316; }
.ui-rank-top { color: #F97316; }
.ui-rank-other { color: #A3A3A3; }

::-webkit-scrollbar { width: 6px; height: 6px; }
::-webkit-scrollbar-track { background: #0A0A0A; }
::-webkit-scrollbar-thumb { background: #262626; border-radius: 9999px; }
::-webkit-scrollbar-thumb:hover { background: #3A3A3A; }
`;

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
  fs.writeFileSync('web/css/app.css', built + THEME_CSS);
  console.log(`Built web/css/app.css (${candidates.size} candidates, ${(built + THEME_CSS).length} bytes)`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
