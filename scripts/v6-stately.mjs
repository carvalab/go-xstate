#!/usr/bin/env node
// Compare this port with the official Stately inspector, for every fixture.
//
//   node scripts/v6-stately.mjs              # 60 seconds of live sessions
//   node scripts/v6-stately.mjs --seconds 30
//   node scripts/v6-stately.mjs --json       # one JSON line per fixture
//
// It reads the pinned xstate version from v6/version.go, starts one actor per
// *.machine.json with @statelyai/sdk's inspector, and prints the viewer URL for
// each. Open the URLs while the process lives: the viewer shows the structure the
// machine really has, which is the reference the rendered diagrams are compared
// against.
//
// Dependencies are installed under scripts/stately/ on first run and are not
// committed. The SDK speaks an internal protocol to wss://sky.stately.ai; this
// script exists to check a pin, not to ship.
import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, '..');
const deps = join(here, 'stately');

const args = process.argv.slice(2);
const seconds = Number(valueOf('--seconds') ?? 60);
const asJSON = args.includes('--json');
const only = valueOf('--only');

function valueOf(flag) {
  const i = args.indexOf(flag);
  return i >= 0 ? args[i + 1] : undefined;
}

// pinnedVersion reads XStateVersion from v6/version.go, so a pin move carries here.
function pinnedVersion() {
  const source = readFileSync(join(root, 'v6', 'version.go'), 'utf8');
  const match = source.match(/XStateVersion = "([^"]+)"/);
  if (!match) throw new Error('v6/version.go has no XStateVersion');
  return match[1];
}

function ensureDeps(version) {
  if (!existsSync(join(deps, 'node_modules', 'xstate', 'package.json'))) {
    console.error(`installing xstate@${version} and @statelyai/sdk in ${deps}`);
    const result = spawnSync(
      'npm',
      ['install', '--silent', '--no-audit', '--no-fund', '--prefix', deps, `xstate@${version}`, '@statelyai/sdk@0.53.1'],
      { stdio: 'inherit' }
    );
    if (result.status !== 0) throw new Error('npm install failed');
  }
  return import(join(deps, 'node_modules', 'xstate', 'dist', 'xstate.cjs.mjs')).then(async () => ({
    xstate: await import('file://' + join(deps, 'node_modules', 'xstate', 'dist', 'xstate.cjs.mjs')),
    sdk: await import('file://' + join(deps, 'node_modules', '@statelyai', 'sdk', 'dist', 'inspect.mjs')),
  }));
}

async function main() {
  const version = pinnedVersion();
  const modules = await ensureDeps(version);
  const { createActor, machineFromJSON } = modules.xstate;
  const { createInspector } = modules.sdk;

  const dir = join(root, 'xstate', 'testdata', 'v6');
  const names = readdirSync(dir)
    .filter((f) => f.endsWith('.machine.json'))
    .map((f) => f.replace('.machine.json', ''))
    .filter((name) => !only || name === only)
    .sort();

  const sessions = [];
  for (const name of names) {
    const definition = JSON.parse(readFileSync(join(dir, name + '.machine.json'), 'utf8'));
    const machine = machineFromJSON(definition);
    const inspector = createInspector();
    const actor = createActor(machine, { inspect: inspector.inspect });
    actor.start();
    sessions.push({ name, actor, inspector });
  }
  await Promise.all(sessions.map((s) => s.inspector.ready));

  for (const s of sessions) {
    const snapshot = s.actor.getSnapshot();
    if (asJSON) {
      console.log(
        JSON.stringify({
          name: s.name,
          version,
          value: snapshot.value,
          url: s.inspector.inspectorUrl,
        })
      );
    } else {
      console.log(`${s.name.padEnd(14)} ${JSON.stringify(snapshot.value)}`);
      console.log(`${''.padEnd(14)} ${s.inspector.inspectorUrl}`);
    }
  }
  if (!asJSON) {
    console.log(`\nxstate ${version}: ${sessions.length} sessions, open the URLs within ${seconds}s`);
  }

  setTimeout(() => {
    for (const s of sessions) s.actor.stop();
    process.exit(0);
  }, seconds * 1000);
}

main().catch((error) => {
  console.error(error.message ?? error);
  process.exit(1);
});
