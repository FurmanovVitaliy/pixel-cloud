// jsdom lays nothing out, so it has no ResizeObserver; components that watch a box get one that
// never reports.
if (!('ResizeObserver' in globalThis)) {
  globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
}
