// Both pages use the same isolated asset root, never the studio bridge.
// Lazy-load the original canvas only while its native dialog is visible.
const module =
  location.hash === '#canvas'
    ? import('./surface/monitorCanvas')
    : import('./scene/desktopOrbit.js')
module.catch(() => window.nsgo?.postMessage(JSON.stringify({ type: 'error' })))
