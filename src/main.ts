import './style.css';
import { SimulationController } from './application/SimulationController.ts';
import { GoWasmAdapter } from './infrastructure/GoWasmAdapter.ts';
import { DashboardApp } from './presentation/DashboardApp.ts';

async function bootstrap(): Promise<void> {
  const statusEl = document.getElementById('wasm-status');
  const canvas = document.getElementById('raft-canvas') as HTMLCanvasElement | null;
  if (!canvas) {
    throw new Error('Missing #raft-canvas element');
  }

  try {
    if (statusEl) {
      statusEl.textContent = 'Loading Go Wasm Runtime...';
    }
    const engine = await GoWasmAdapter.load('/raft.wasm', '/wasm_exec.js');
    const controller = new SimulationController(engine);
    new DashboardApp(controller, canvas);

    if (statusEl) {
      statusEl.textContent = 'Go 1.23 Wasm Engine Active (60 FPS)';
      statusEl.className =
        'inline-flex items-center gap-1.5 rounded-full border border-emerald-500/40 bg-emerald-500/15 px-3 py-1 text-xs font-semibold text-emerald-300';
    }
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    if (statusEl) {
      statusEl.textContent = `Wasm Init Error: ${message}`;
      statusEl.className =
        'inline-flex items-center gap-1.5 rounded-full border border-rose-500/40 bg-rose-500/15 px-3 py-1 text-xs font-semibold text-rose-300';
    }
  }
}

void bootstrap();
