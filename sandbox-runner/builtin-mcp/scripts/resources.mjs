import { mkdir, copyFile, chmod, readFile, writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { dirname, join } from 'node:path';

// Bundle KIKO's canonical inputs with the Runner's existing exit/result
// schemas. The runtime reads only this local artifact and never forwards the
// source metadata to a model.
const output = new URL('../dist/assets/', import.meta.url);
const inputs = new URL('../../../contracts/mcp/', import.meta.url);
const outputSchemas = JSON.parse(
  await readFile(
    new URL('../contracts/json-schema/builtin/tool-output-schemas.json', import.meta.url),
    'utf8',
  ),
);
const tools = await Promise.all(
  Object.entries(outputSchemas).map(async ([name, outputSchema]) => {
    const { description, inputSchema } = JSON.parse(
      await readFile(new URL(name + '.json', inputs), 'utf8'),
    );
    if (typeof description !== 'string' || inputSchema?.type !== 'object')
      throw new Error('Invalid canonical input definition for ' + name);
    return { name, description, inputSchema, outputSchema };
  }),
);
await mkdir(output, { recursive: true });
// Bake the release allowlist into the image. A launch response can only
// supply values, never declare its own variable names or redaction policy.
const plugins = JSON.parse(
  await readFile(
    new URL(
      '../../../backend/internal/platform/service/catalog/plugins/manifest.json',
      import.meta.url,
    ),
    'utf8',
  ),
);
const policies = plugins
  .filter((p) => p.execution_kind === 'cli')
  .map(({ key, cli }) => {
    const { env = {}, defaults = {}, config_dir } = cli;
    return { key, env, defaults, config_dir };
  });
await writeFile(new URL('cli-policy.json', output), JSON.stringify(policies) + '\n');
await writeFile(new URL('bash-tools.json', output), JSON.stringify({ tools }) + '\n');
for (const name of ['apply_patch', 'view_image']) {
  const { description, inputSchema } = JSON.parse(
    await readFile(new URL(name + '.json', inputs), 'utf8'),
  );
  if (typeof description !== 'string' || inputSchema?.type !== 'object')
    throw new Error('Invalid canonical tool definition for ' + name);
  await writeFile(
    new URL(name.replaceAll('_', '-') + '.json', output),
    JSON.stringify({ name, description, inputSchema }) + '\n',
  );
}
await copyFile(
  new URL('../contracts/json-schema/builtin/activity.json', import.meta.url),
  new URL('activity.json', output),
);

// The pinned macOS prebuild publishes spawn-helper without its executable
// bit. Package an executable copy, leaving shared installed dependencies alone.
if (process.platform === 'darwin') {
  const require = createRequire(import.meta.url);
  const { native } = require('node-pty');
  const root = dirname(require.resolve('node-pty/package.json'));
  const loaded = Object.keys(require.cache).find(
    (path) =>
      path.startsWith(root + '/') &&
      path.endsWith('/pty.node') &&
      require.cache[path].exports === native,
  );
  if (!loaded) throw new Error('PTY native module identity unavailable.');
  const helper = new URL('pty-spawn-helper', output);
  await copyFile(join(dirname(loaded), 'spawn-helper'), helper);
  await chmod(helper, 0o755);
}

// Claude Code gets a separate file/search projection. The execution worker
// and Engine bridge do not change the shared Bash contracts.
const claudeTools = await Promise.all(
  ['Read', 'Write', 'Edit', 'Glob', 'Grep'].map(async (name) => {
    const { description, inputSchema } = JSON.parse(
      await readFile(new URL('claude_' + name + '.json', inputs), 'utf8'),
    );
    return { name, description, inputSchema };
  }),
);
await writeFile(new URL('claude-tools.json', output), JSON.stringify(claudeTools) + '\n');
