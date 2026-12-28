import { execFileSync } from 'node:child_process';
import { copyFileSync, existsSync, mkdirSync } from 'node:fs';
import { join } from 'node:path';

const publicDir = join(process.cwd(), 'public');
mkdirSync(publicDir, { recursive: true });

const goroot = execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim();
const wasmExecCandidates = [
  join(goroot, 'lib', 'wasm', 'wasm_exec.js'),
  join(goroot, 'misc', 'wasm', 'wasm_exec.js')
];

const wasmExecSrc = wasmExecCandidates.find((candidate) => existsSync(candidate));
if (!wasmExecSrc) {
  throw new Error(`Could not locate wasm_exec.js under GOROOT (${goroot})`);
}

copyFileSync(wasmExecSrc, join(publicDir, 'wasm_exec.js'));

execFileSync('go', ['build', '-ldflags=-s -w', '-o', join(publicDir, 'raft.wasm'), './cmd/wasm'], {
  stdio: 'inherit',
  env: {
    ...process.env,
    GOOS: 'js',
    GOARCH: 'wasm'
  }
});

console.log(`Built public/raft.wasm and copied wasm_exec.js from ${wasmExecSrc}`);
