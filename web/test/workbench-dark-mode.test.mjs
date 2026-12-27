import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { Window } from 'happy-dom';
import { parse, compileScript } from '@vue/compiler-sfc';
import esbuild from 'esbuild';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const webRoot = path.resolve(__dirname, '..');

const LEGACY_EMERALD_HEXES = ['#0F8167', '#EAF8F3', '#9EDFC8', '#0B6A55'];

const win = new Window({ url: 'http://127.0.0.1:5173/#/?ws=w&view=employees' });
for (const name of [
  'Event', 'EventTarget', 'PointerEvent', 'location', 'history', 'window', 'document', 'navigator',
  'localStorage', 'sessionStorage', 'HTMLElement', 'Element', 'SVGElement', 'Node', 'Text', 'Comment',
  'Image', 'InputEvent', 'MouseEvent', 'KeyboardEvent', 'HTMLInputElement', 'HTMLSelectElement',
  'HTMLTextAreaElement', 'Document', 'MutationObserver', 'ResizeObserver', 'getComputedStyle',
  'requestAnimationFrame', 'cancelAnimationFrame', 'matchMedia',
]) {
  if (name === 'window') {
    globalThis.window = win;
  } else if (win[name] !== undefined) {
    Object.defineProperty(globalThis, name, {
      configurable: true,
      writable: true,
      value:
        typeof win[name] === 'function' &&
        ['getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame', 'matchMedia'].includes(name)
          ? win[name].bind(win)
          : win[name],
    });
  }
}

const built = await esbuild.build({
  stdin: {
    contents: `
      export { default as Direction2App } from './src/direction2/Direction2App.vue';
      export { d2ThemeOverrides, d2DarkThemeOverrides } from './src/direction2/styles/theme-overrides.ts';
      export { readHomeTheme, saveHomeTheme } from './src/direction2/api/home.ts';
      export { createApp, h, nextTick } from 'vue';
    `,
    resolveDir: webRoot,
    loader: 'ts',
  },
  bundle: true,
  write: false,
  format: 'esm',
  platform: 'node',
  loader: { '.css': 'empty' },
  define: {
    'import.meta.env.VITE_PLATFORM_REAL': 'true',
    'import.meta.env.DEV': 'false',
  },
  plugins: [
    {
      name: 'vue-test',
      setup(build) {
        build.onLoad({ filter: /\.vue$/ }, async ({ path: filePath }) => {
          const source = await fs.readFile(filePath, 'utf8');
          const { descriptor } = parse(source);
          return {
            contents: compileScript(descriptor, { id: filePath, inlineTemplate: true }).content,
            loader: 'ts',
          };
        });
      },
    },
  ],
});

const { Direction2App, d2ThemeOverrides, d2DarkThemeOverrides, readHomeTheme, saveHomeTheme, createApp, nextTick } =
  await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text, 'utf8').toString('base64')}`);

const pause = async (ms = 40) => {
  await nextTick();
  await new Promise(resolve => setTimeout(resolve, ms));
  await nextTick();
};

test('design-tokens.css defines complete :root[data-theme="dark"] and .d2-app[data-theme="dark"] tokens without legacy hexes', async () => {
  const css = await fs.readFile(path.join(webRoot, 'src/direction2/styles/design-tokens.css'), 'utf8');
  assert.match(css, /:root\[data-theme='dark'\]/);
  assert.match(css, /\.d2-app\[data-theme='dark'\]/);
  assert.match(css, /color-scheme:\s*dark;/);

  const darkSection = css.slice(css.indexOf(":root[data-theme='dark']"));
  for (const token of [
    '--id-bg-canvas:',
    '--id-bg-surface:',
    '--id-bg-subtle:',
    '--id-bg-muted:',
    '--id-bg-hover:',
    '--id-border-hairline:',
    '--id-border-subtle:',
    '--id-border-strong:',
    '--id-text-primary:',
    '--id-text-secondary:',
    '--id-text-muted:',
    '--id-text-placeholder:',
    '--id-text-inverse:',
    '--id-accent-primary:',
    '--id-accent-primary-soft:',
    '--id-accent-primary-border:',
    '--id-status-success:',
    '--id-status-warning:',
    '--id-status-danger:',
    '--id-status-info:',
    '--id-focus-ring:',
  ]) {
    assert.ok(darkSection.includes(token), `Missing dark token ${token}`);
  }

  for (const legacy of LEGACY_EMERALD_HEXES) {
    assert.equal(css.toUpperCase().includes(legacy), false, `Found forbidden legacy emerald ${legacy} in design-tokens.css`);
  }

  // Guard high-contrast dark-mode inversion for SHA-pinned monochrome primary directory buttons
  assert.match(css, /:root\[data-theme='dark'\]\s+\.workforce-list-container\s+\.wf-header-primary-btn/);
  assert.match(css, /:root\[data-theme='dark'\]\s+\.workforce-list-container\s+\.wf-card-primary-btn/);
  assert.match(css, /--n-color:\s*#F3F2EE\s*!important/);
  assert.match(css, /--n-text-color:\s*#111113\s*!important/);

  const peSrc = await fs.readFile(path.join(webRoot, 'src/direction2/views/PlatformEmployeesView.vue'), 'utf8');
  assert.match(peSrc, /:root\[data-theme='dark'\]\s+\.pe-primary-btn/);
  assert.equal((peSrc.match(/class="pe-primary-btn"/g) || []).length, 3);
});

test('theme-overrides.ts exports d2DarkThemeOverrides harmonized with obsidian/graphite dark tokens', async () => {
  const src = await fs.readFile(path.join(webRoot, 'src/direction2/styles/theme-overrides.ts'), 'utf8');
  assert.ok(d2ThemeOverrides && typeof d2ThemeOverrides === 'object');
  assert.ok(d2DarkThemeOverrides && typeof d2DarkThemeOverrides === 'object');
  assert.equal(d2DarkThemeOverrides.common?.bodyColor, '#111113');
  assert.equal(d2DarkThemeOverrides.common?.cardColor, '#1A1A1E');
  assert.equal(d2DarkThemeOverrides.common?.primaryColor, '#2BCF99');
  assert.equal(d2DarkThemeOverrides.common?.textColor1, '#F3F2EE');
  assert.equal(d2DarkThemeOverrides.Button?.textColorPrimary, '#06120E');
  assert.equal(d2DarkThemeOverrides.Button?.textColorTextPrimary, '#3FD9A6');
  assert.equal(d2DarkThemeOverrides.Input?.caretColor, '#3FD9A6');
  assert.equal(d2DarkThemeOverrides.Tabs?.barColor, '#F3F2EE');

  for (const legacy of LEGACY_EMERALD_HEXES) {
    assert.equal(src.toUpperCase().includes(legacy), false, `Found forbidden legacy emerald ${legacy} in theme-overrides.ts`);
  }
});

test('grokbot-chat.css defines dark-mode chat tokens for surfaces, gradients, bubbles, and shadows', async () => {
  const css = await fs.readFile(path.join(webRoot, 'src/direction2/styles/grokbot-chat.css'), 'utf8');
  assert.match(css, /:root\[data-theme='dark'\]\s+\.conversation-workspace/);
  assert.match(css, /:root\[data-theme='dark'\]\s+\.session-panel/);
  assert.match(css, /:root\[data-theme='dark'\]\s+\.d2-conversations-page/);
  assert.match(css, /:root\[data-theme='dark'\]\s+\.single-chat-shell/);

  const darkSection = css.slice(css.indexOf(":root[data-theme='dark']"));
  for (const token of [
    '--gb-bg-pane:',
    '--gb-bg-sidebar:',
    '--gb-bg-drawer:',
    '--gb-bg-elevated:',
    '--gb-bg-header-fade:',
    '--gb-bg-dock-fade:',
    '--gb-bubble-user-fill:',
    '--gb-bubble-user-text:',
    '--gb-bubble-agent-fill:',
    '--gb-text-primary:',
    '--gb-border-secondary:',
    '--gb-accent:',
    '--gb-shadow-island:',
  ]) {
    assert.ok(darkSection.includes(token), `Missing dark chat token ${token}`);
  }

  for (const legacy of LEGACY_EMERALD_HEXES) {
    assert.equal(css.toUpperCase().includes(legacy), false, `Found forbidden legacy emerald ${legacy} in grokbot-chat.css`);
  }
});

test('Direction2App.vue wires Naive UI darkTheme, d2DarkThemeOverrides, kiko:home-theme, mark-dark.svg, and rail invariants', async () => {
  const src = await fs.readFile(path.join(webRoot, 'src/direction2/Direction2App.vue'), 'utf8');
  assert.match(src, /\bdarkTheme\b/);
  assert.match(src, /\bd2DarkThemeOverrides\b/);
  assert.match(src, /:theme="isDark \? darkTheme : null"/);
  assert.match(src, /:theme-overrides="isDark \? d2DarkThemeOverrides : d2ThemeOverrides"/);
  assert.match(src, /readHomeTheme/);
  assert.match(src, /saveHomeTheme/);
  assert.match(src, /\/brand\/mark-dark\.svg/);
  assert.match(src, /\/brand\/mark\.svg/);
  assert.match(src, /t\('home\.theme\.toDark'\)/);
  assert.match(src, /t\('home\.theme\.toLight'\)/);
  assert.match(src, /data-testid="workbench-theme-toggle"/);
  assert.match(src, /\.d2-rail-nav\.collapsed\s*\{[\s\S]*?width:\s*58px;/);
  assert.match(src, /<AuthView[\s\S]*?:theme="homeTheme"/);
  assert.match(src, /<InvitationView[\s\S]*?:theme="homeTheme"/);
  assert.equal(src.includes('↗'), false);
  for (const legacy of LEGACY_EMERALD_HEXES) {
    assert.equal(src.toUpperCase().includes(legacy), false, `Found forbidden legacy emerald ${legacy} in Direction2App.vue`);
  }

  const inviteSrc = await fs.readFile(path.join(webRoot, 'src/direction2/views/InvitationView.vue'), 'utf8');
  assert.match(inviteSrc, /<AuthView[\s\S]*?:theme="theme\b/);
});

test('Vue scoped styles never wrap :root[data-theme="dark"] in :global(...) which truncates descendant selectors', async () => {
  const collectVue = async (dir) => {
    const out = [];
    for (const entry of await fs.readdir(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) out.push(...await collectVue(full));
      else if (entry.name.endsWith('.vue')) out.push(full);
    }
    return out;
  };
  const vueFiles = await collectVue(path.join(webRoot, 'src'));
  for (const file of vueFiles) {
    const content = await fs.readFile(file, 'utf8');
    assert.doesNotMatch(
      content,
      /:global\(\s*:root\[data-theme=['"]dark['"]\]\s*\)/,
      `Forbidden :global(:root[data-theme='dark']) truncates descendant selectors in ${path.relative(webRoot, file)}`,
    );
  }
});

test('Workbench defaults to light mode when localStorage is empty and toggles/persists dark mode with mark-dark.svg', async () => {
  win.localStorage.clear();
  assert.equal(readHomeTheme(), 'light');

  const errors = [];
  globalThis.fetch = async (url) => {
    const s = String(url);
    if (s === '/api/v1/me') return Response.json({ user: { id: 'u1', name: 'Owner', email: 'owner@example.test' } });
    if (s.includes('/api/v1/workspaces?')) return Response.json({ items: [{ id: 'w', name: 'Workspace', role: 'owner', version: 1 }], total: 1 });
    if (s === '/api/v1/workspaces/w') return Response.json({ id: 'w', name: 'Workspace', role: 'owner', version: 1 });
    if (s.includes('/agents?')) return Response.json({ items: [], total: 0, page: 1, page_size: 20 });
    if (s.includes('/model-profiles')) return Response.json({ items: [], total: 0, page: 1, page_size: 20 });
    if (s.includes('/human-requests/summary')) return Response.json({ pending: 0 });
    return Response.json({ error: { message: 'not implemented' } }, { status: 404 });
  };

  win.history.replaceState(null, '', '/#/?ws=w&view=employees');
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp(Direction2App);
  app.config.errorHandler = err => errors.push(String(err));
  app.mount(host);
  try {
    await pause();
    await pause();

    // 1. Default light mode invariants
    assert.equal(document.documentElement.dataset.theme, 'light');
    assert.equal(document.documentElement.style.colorScheme, 'light');
    const shell = host.querySelector('.d2-shell');
    assert.ok(shell);
    assert.equal(shell.getAttribute('data-theme'), 'light');
    const logoImg = host.querySelector('.brand-logo img');
    assert.ok(logoImg);
    assert.equal(logoImg.getAttribute('src'), '/brand/mark.svg');

    // 2. Toggle to dark mode via topbar button
    const toggleBtn = host.querySelector('[data-testid="workbench-theme-toggle"]');
    assert.ok(toggleBtn);
    assert.equal(toggleBtn.getAttribute('aria-pressed'), 'false');
    toggleBtn.click();
    await pause();

    assert.equal(win.localStorage.getItem('kiko:home-theme'), 'dark');
    assert.equal(document.documentElement.dataset.theme, 'dark');
    assert.equal(document.documentElement.style.colorScheme, 'dark');
    assert.equal(shell.getAttribute('data-theme'), 'dark');
    assert.equal(logoImg.getAttribute('src'), '/brand/mark-dark.svg');
    assert.equal(toggleBtn.getAttribute('aria-pressed'), 'true');

    // 3. Toggle back to light mode
    toggleBtn.click();
    await pause();

    assert.equal(win.localStorage.getItem('kiko:home-theme'), 'light');
    assert.equal(document.documentElement.dataset.theme, 'light');
    assert.equal(shell.getAttribute('data-theme'), 'light');
    assert.equal(logoImg.getAttribute('src'), '/brand/mark.svg');
    assert.equal(toggleBtn.getAttribute('aria-pressed'), 'false');
    assert.deepEqual(errors, []);
  } finally {
    app.unmount();
    host.remove();
    await pause();
  }
});

test('Workbench boots directly into dark mode when kiko:home-theme is persisted as dark', async () => {
  win.localStorage.clear();
  saveHomeTheme('dark');
  assert.equal(readHomeTheme(), 'dark');

  const errors = [];
  win.history.replaceState(null, '', '/#/?ws=w&view=employees');
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp(Direction2App);
  app.config.errorHandler = err => errors.push(String(err));
  app.mount(host);
  try {
    await pause();
    await pause();

    assert.equal(document.documentElement.dataset.theme, 'dark');
    assert.equal(document.documentElement.style.colorScheme, 'dark');
    assert.equal(host.querySelector('.d2-shell')?.getAttribute('data-theme'), 'dark');
    assert.equal(host.querySelector('.brand-logo img')?.getAttribute('src'), '/brand/mark-dark.svg');
    assert.deepEqual(errors, []);
  } finally {
    app.unmount();
    host.remove();
    win.localStorage.clear();
    document.documentElement.dataset.theme = 'light';
    await pause();
  }
});
