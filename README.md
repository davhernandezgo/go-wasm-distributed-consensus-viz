<div align="center">

# 🧭 Raft Consensus Simulator — Go WebAssembly + 60 FPS Canvas

[![CI Pipeline](https://github.com/davhernandezgo/go-wasm-distributed-consensus-viz/actions/workflows/ci.yml/badge.svg)](https://github.com/davhernandezgo/go-wasm-distributed-consensus-viz/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.23+-00ADD8?style=for-the-badge&logo=go&logoColor=white)](https://go.dev/)
[![WebAssembly](https://img.shields.io/badge/WebAssembly-GOOS%3Djs%20Wasm-654FF0?style=for-the-badge&logo=webassembly&logoColor=white)](https://webassembly.org/)
[![TypeScript](https://img.shields.io/badge/TypeScript-5.8_Strict-3178C6?style=for-the-badge&logo=typescript&logoColor=white)](https://www.typescriptlang.org/)
[![HTML5 Canvas](https://img.shields.io/badge/Canvas_2D-60_FPS-E34F26?style=for-the-badge&logo=html5&logoColor=white)](https://developer.mozilla.org/en-US/docs/Web/API/Canvas_API)
[![Tailwind CSS](https://img.shields.io/badge/Tailwind_CSS-v4-06B6D4?style=for-the-badge&logo=tailwindcss&logoColor=white)](https://tailwindcss.com/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow?style=for-the-badge)](LICENSE)

**A spec-faithful Raft distributed consensus engine written in pure Go (Clean Architecture), compiled to WebAssembly (`GOOS=js GOARCH=wasm`), and visualized at a steady 60 FPS on HTML5 Canvas with real-time formal safety invariant verification.**

</div>

---

## 🎯 Motivación Técnica & "¿Por qué esta Tecnología?"

Comprender algoritmos de consenso distribuido como **Raft** (Ongaro & Ousterhout) suele ser difícil con diagramas estáticos: el comportamiento emergente ante **votos divididos (*split votes*)**, **particiones de red (*split-brain*)**, **caídas de líder en mitad de una replicación** y la **regla de commit del término actual (§5.4.2)** solo se domina cuando puedes observar e inyectar fallos en tiempo real.

La mayoría de visualizadores web reimplementan una versión simplificada en JavaScript que diverge del código real de producción. Este proyecto toma la ruta opuesta:

1. **Un solo núcleo de consenso en Go nativo**: la máquina de estados Raft, la red discreta particionable y el verificador de invariantes viven en `internal/domain/raft` en **Go puro**, sin dependencias externas y verificable con `go test -race` y un binario CLI nativo.
2. **Compilación directa a WebAssembly (`GOOS=js GOARCH=wasm`)**: el exactamente mismo código Go que corre en servidor/CLI se ejecuta dentro del navegador del usuario a latencia cero de red y sin backend stateful.
3. **Renderizado 2D en HTML5 Canvas a 60 FPS**: en lugar de mutar cientos de nodos SVG/DOM por segundo durante ráfagas de *heartbeats* y *AppendEntries*, un bucle `requestAnimationFrame` con acumulador de paso fijo dibuja arcos de timeout, paquetes RPC sobre curvas de Bézier cuadráticas y bloques de log directamente en Canvas HiDPI.

### Tabla Comparativa de Trade-offs

| Criterio | **Go → WebAssembly + HTML5 Canvas (Elegido)** | **JavaScript/React + SVG DOM** | **Backend Go + WebSockets Streaming** |
| :--- | :--- | :--- | :--- |
| **Fidelidad de producción** | **Alta**: usa structs, slices, reglas de término y tests `-race` reales en Go | **Media**: requiere reescribir la lógica en JS sin paridad con backend Go | **Alta**: corre Go nativo en servidor |
| **Latencia & Costo de Hosting** | **0 ms locales** (100% estático en CDN / Nginx, cero estado por usuario) | **0 ms locales** (100% estático) | **20–120 ms RTT** + costo de compute/sesión por usuario |
| **Rendimiento visual (60 FPS)** | **Óptimo**: Canvas 2D HiDPI evita *layout thrashing* con decenas de RPCs simultáneos | **Degrada** al animar muchos nodos/paquetes SVG en el DOM | Depende del cliente y saturación de frames WS |
| **Tamaño inicial de carga** | **~3.1 MB** (`raft.wasm` con `-ldflags="-s -w"`) + `wasm_exec.js` | **~150–300 KB** JS | **~150 KB** JS + handshake WS |
| **Reproducibilidad determinista** | **100% reproducible** vía PRNG `SplitMix64` con semilla y reloj lógico por *ticks* | Posible, pero acoplada al event loop JS | Difícil de pausar/step-by-step por cliente |

---

## 📐 Arquitectura & Diagramas Mermaid

El sistema aplica **Clean Architecture** tanto en el backend compilado a Wasm (Go) como en la capa de visualización (TypeScript):

```mermaid
flowchart TD
    subgraph Browser["Browser Runtime (60 FPS Mission Control)"]
        UI["DashboardApp + Tailwind CSS v4<br/>(Controls, Log Table, Invariants, Events)"]
        CANVAS["CanvasRenderer (HiDPI 60 FPS)<br/>Nodes, Election Rings, Bezier RPC Packets"]
        CTRL["SimulationController<br/>(Fixed-Timestep Accumulator & Fault Actions)"]
        PORT["IRaftEnginePort + GoWasmAdapter<br/>(TypeScript Strict Boundary)"]
    end

    subgraph GoWasm["Go 1.23 WebAssembly Module (raft.wasm)"]
        BRIDGE["cmd/wasm/main.go<br/>(syscall/js globalThis.RaftWasmEngine)"]
        APP["internal/application/simulator<br/>(ClusterSimulator, Presets, Snapshot Projection)"]
        DOMAIN["internal/domain/raft<br/>(Node State Machine, Network Fabric, SplitMix64, CheckInvariants)"]
    end

    CLI["cmd/cli/main.go<br/>(Native Go Headless Runner)"]

    UI --> CTRL
    CANVAS --> CTRL
    CTRL --> PORT
    PORT -- "JSON Snapshot / RPC Calls" --> BRIDGE
    BRIDGE --> APP
    APP --> DOMAIN
    CLI --> APP
```

### Flujo de Consenso, Partición *Split-Brain* y Curación

```mermaid
sequenceDiagram
    participant C as Client Proposal
    participant L0 as Node 0 (Old Leader T1)
    participant NET as Simulated Network Fabric
    participant M as Majority [N2, N3, N4]
    participant INV as CheckInvariants

    C->>L0: ProposeCommand("SET balance=100")
    L0->>NET: AppendEntries(T1, idx=1)
    NET->>M: Quorum Replicated -> Commit idx=1
    Note over L0,M: Chaos: Split-Brain Partition [N0,N1] | [N2,N3,N4]
    L0--xM: Heartbeats Dropped Across Partition
    Note over M: Election Timeout Expires on Majority
    M->>M: RequestVote(T2) -> N3 Elected Leader (T2)
    C->>M: ProposeCommand("SET balance=250")
    M->>M: Majority Commits idx=2 (T2)
    Note over L0,M: HealPartition() Restores Full Mesh
    M->>L0: AppendEntries(T2, prevIdx=1)
    L0->>L0: Step Down to Follower (T2) & Overwrite Uncommitted Suffix
    INV-->>M: Election Safety=PASS | Log Matching=PASS | State Machine Safety=PASS
```

### Explicación de cada Bloque

- **`internal/domain/raft`**: Núcleo puro en Go sin I/O ni `syscall/js`. Modela cada nodo Raft (`Follower`, `Candidate`, `Leader`, `Crashed`), el tejido de red discreto (`Network`) con latencia, *jitter*, pérdida aleatoria de paquetes y particiones por grupos, y el verificador formal `CheckInvariants` que evalúa en cada *tick* **Election Safety**, **Log Matching** y **State Machine Safety**.
- **`internal/application/simulator`**: `ClusterSimulator` coordina los *ticks* del reloj lógico, enruta propuestas al líder de mayor término activo, mantiene un *ring buffer* acotado de eventos y proyecta `ClusterSnapshot` inmutables.
- **`cmd/wasm` & `cmd/cli`**: Dos adaptadores primarios sobre exactamente el mismo caso de uso: el puente `syscall/js` para el navegador (`globalThis.RaftWasmEngine`) y un ejecutor CLI nativo en Go para validar escenarios *split-brain* y *failover* en milisegundos.
- **`src/` (TypeScript Clean Architecture)**: Separa modelos puros y geometría vectorial (`src/domain/`), el controlador de bucle a paso fijo (`src/application/`), el cargador Wasm (`src/infrastructure/`) y el renderizador Canvas + controles Tailwind (`src/presentation/`).

---

## 🔬 Deep-Dive: ¿Cómo se Hizo y Cómo Funciona por Dentro?

### 1. Regla de Seguridad de Commit del Término Actual (§5.4.2) y Truncado de Conflictos (§5.3)

En Raft, un nuevo líder **no puede** declarar comprometida (*committed*) directamente una entrada heredada de un término anterior solo por contar réplicas: primero debe replicar y comprometer una entrada de su **término actual** (`n.termAt(idx) == n.currentTerm`), lo cual compromete indirectamente todo el prefijo previo gracias al *Log Matching Property*:

```go
// internal/domain/raft/node.go
for idx := n.LastLogIndex(); idx > n.commitIndex; idx-- {
    if n.termAt(idx) != n.currentTerm {
        continue // §5.4.2: nunca comprometer directamente entradas de términos anteriores
    }
    replicated := 1 // líder incluido
    for peer := NodeID(0); int(peer) < n.totalNodes; peer++ {
        if peer != n.id && n.matchIndex[peer] >= idx {
            replicated++
        }
    }
    if replicated > n.totalNodes/2 {
        n.commitIndex = idx
        n.lastApplied = idx
        break
    }
}
```

Además, cuando un seguidor detecta discrepancia en `PrevLogIndex` / `PrevLogTerm`, devuelve `ConflictTerm` y `ConflictIdx` (primer índice de ese término en conflicto) para que el líder retroceda `nextIndex[peer]` rápidamente en vez de decrementar de uno en uno.

### 2. Red Simulada Discreta y Particiones Visuales

`Network.Send` asigna a cada RPC un `SentTick` y `ArrivalTick = tick + baseLatency + jitter`. Si emisor y receptor pertenecen a `PartitionGroup` distintos (o cae dentro de `DropRate`), el paquete se marca `Dropped` con `DropTick` a mitad de trayecto, permitiendo al `CanvasRenderer` dibujar la cruz roja `✕` en el punto exacto donde la partición bloqueó el mensaje.

### 3. Puente Go ↔ WebAssembly (`syscall/js`) y Bucle 60 FPS sin *Jitter*

En `cmd/wasm/main.go`, Go registra `globalThis.RaftWasmEngine` y permanece vivo con `select {}`. Desde TypeScript, `SimulationController` desacopla la tasa de refresco visual (**60 FPS** en `requestAnimationFrame`) de la velocidad de simulación lógica (**4 a 60 ticks/s**) mediante un acumulador de tiempo fijo con *clamp* ante pestañas en segundo plano (`Math.min(100, deltaMs)`).

---

## 📂 Estructura del Código

```text
go-wasm-distributed-consensus-viz/
├── .github/
│   ├── PULL_REQUEST_TEMPLATE.md          # Checklist de verificación Go + Wasm + TS + Docker
│   └── workflows/ci.yml                  # Pipeline CI: gofmt, go vet (native+wasm), -race, Vitest, Docker
├── cmd/
│   ├── cli/main.go                       # Runner CLI nativo en Go para escenarios Raft sin navegador
│   └── wasm/main.go                      # Entrypoint GOOS=js GOARCH=wasm (bridge syscall/js)
├── internal/
│   ├── domain/raft/
│   │   ├── types.go                      # Entidades: Role, Term, LogEntry, Message, SafetyReport
│   │   ├── rng.go                        # PRNG determinista SplitMix64 (sin estado global)
│   │   ├── node.go                       # Máquina de estados Raft completa (§5.1 - §5.4)
│   │   ├── network.go                    # Red asíncrona con jitter, drop rate y particiones
│   │   ├── invariants.go                 # Verificador formal de Election Safety, Log Matching y Commit
│   │   └── node_test.go                  # Tests unitarios del protocolo Raft e invariantes
│   └── application/simulator/
│       ├── service.go                    # ClusterSimulator: presets, propuestas, snapshots y métricas
│       └── service_test.go               # Tests de integración: split-brain + heal y crash failover
├── scripts/
│   └── build-wasm.mjs                    # Compila public/raft.wasm y copia wasm_exec.js (Go 1.23 & 1.24+)
├── src/
│   ├── domain/
│   │   ├── RaftSnapshot.ts               # Tipos estrictos TS y parsers runtime de snapshots Wasm
│   │   └── ViewportGeometry.ts           # Geometría de anillo, curvas Bézier cuadráticas y hit-testing
│   ├── application/
│   │   └── SimulationController.ts       # Controlador 60 FPS, paso fijo, comandos y acciones chaos
│   ├── infrastructure/
│   │   └── GoWasmAdapter.ts              # Puerto IRaftEnginePort y carga WebAssembly.instantiateStreaming
│   ├── presentation/
│   │   ├── CanvasRenderer.ts             # Renderizador HiDPI 2D: anillos de timeout, paquetes, logs
│   │   └── DashboardApp.ts               # Bindings DOM, inspector de nodo, tabla de logs y trazas
│   ├── style.css                         # Tailwind CSS v4
│   └── main.ts                           # Bootstrap de la aplicación
├── tests/
│   ├── viewportGeometry.test.ts          # Tests unitarios de geometría y progreso Bézier
│   └── simulationController.test.ts      # Tests del controlador con puerto simulado
├── Dockerfile                            # Build multi-stage: Go 1.23 Wasm -> Node 22 Vite -> Nginx 1.27
├── nginx.conf                            # MIME application/wasm y SPA routing
├── go.mod                                # Módulo Go puro sin dependencias de terceros
├── package.json                          # Scripts de build Wasm, lint, typecheck, Vitest y Vite
├── tsconfig.json                         # TypeScript strict + noUncheckedIndexedAccess
├── vite.config.ts                        # Vite 6 + @tailwindcss/vite
└── vitest.config.ts                      # Vitest + cobertura V8 con umbrales mínimos
```

---

## 🚀 Guía de Inicio Rápido (Paso a Paso)

### Prerrequisitos

- **Go** `1.23+` (probado también con Go `1.25`)
- **Node.js** `20+` / `22 LTS` y **npm** `10+`
- **Docker** *(opcional, para construir y servir el contenedor Nginx)*

### 1. Clonar el repositorio

```bash
git clone https://github.com/davhernandezgo/go-wasm-distributed-consensus-viz.git
cd go-wasm-distributed-consensus-viz
```

### 2. Instalar dependencias frontend

```bash
npm install
```

### 3. Compilar Go a WebAssembly y ejecutar en modo desarrollo

```bash
npm run dev
```
*(El script `predev` ejecuta automáticamente `node scripts/build-wasm.mjs`, generando `public/raft.wasm` y copiando `public/wasm_exec.js` antes de abrir Vite).*

### 4. Ejecutar la suite completa de tests (Go + TypeScript)

```bash
# Tests nativos en Go con Race Detector y cobertura
go test -v -race -covermode=atomic -coverprofile=coverage.out ./internal/...

# Verificación CLI nativa del escenario Split-Brain
go run ./cmd/cli -scenario split-brain -ticks 200

# Lint, TypeScript strict check y Vitest con cobertura
npm run lint && npm run typecheck && npm run test:coverage
```

### 5. Compilar para producción o ejecutar con Docker

```bash
# Build local (Wasm + Vite dist/)
npm run build

# O vía Docker multi-stage (Nginx sirviendo raft.wasm + dist/ en puerto 8080)
docker build -t raft-wasm-viz .
docker run --rm -p 8080:80 raft-wasm-viz
```

---

## 🧪 Estrategia de Pruebas & Calidad

- **Tests de Dominio & Protocolo en Go (`internal/domain/raft/node_test.go`)**:
  - Convergencia de elección inicial con reloj determinista (`SplitMix64`).
  - Replicación de entradas y avance de `commitIndex` por quórum mayoritario.
  - Rechazo de voto a candidato con término mayor pero log desactualizado (**§5.4.1**).
  - Truncado de sufijos conflictivos en `AppendEntries` (**§5.3**).
  - Validación estricta de la regla **§5.4.2** (prohibido comprometer entradas de términos previos sin comprometer una del término actual).
  - Detección automática de violaciones de *Election Safety* ante líderes duales en un mismo término.
- **Tests Chaos & Integración (`internal/application/simulator/service_test.go`)**:
  - Escenario **Split-Brain + Heal**: aísla al líder inicial y un seguidor, fuerza una escritura rechazada/no comprometida en la minoría, espera elección de nuevo líder en la mayoría, compromete estado canónico y verifica al sanar la partición que el ex-líder da paso atrás (*step down*) y sobrescribe su entrada huérfana.
  - Escenario **Crash & Failover**: caída abrupta del líder, reelección en quórum reducido y recuperación del nodo como `Follower`.
- **Tests Frontend (`tests/`)**:
  - Validación matemática de posicionamiento en anillo, *hit-testing* de nodos, interpolación de progreso para paquetes entregados/perdidos y curvas Bézier cuadráticas.
  - Cobertura de `SimulationController`: acumulador de paso fijo, pausa/reanudación, *crash/recover* y ciclo de partición.

---

## 👤 Autor y Contacto

**David E. Hernandez G.** — Senior Backend Software Engineer (Go & Java / Distributed Systems)

- GitHub: [@davhernandezgo](https://github.com/davhernandezgo)
- LinkedIn: [linkedin.com/in/davhernandezgo](https://www.linkedin.com/in/davhernandezgo/)
- Email: [davhernandezgo@gmail.com](mailto:davhernandezgo@gmail.com)
