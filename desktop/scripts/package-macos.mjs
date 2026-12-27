import { join } from 'node:path'
import { cwd, packageMac, productName as name, run } from './macos-bundle.mjs'

const id = 'app.workflowlite.desktop'
packageMac({ name, id, binaries: ['workflow-lite', 'wl-node'] }, () => {
  // An externally configured target directory must not leave us packaging an
  // older bundle of the same version.
  const target = join(cwd, 'src-tauri/target')
  process.env.CARGO_TARGET_DIR = target
  run(process.execPath, 'scripts/tauri.mjs', 'build', '--bundles', 'app', '--', '--locked')
  return join(target, 'release/bundle/macos', name + '.app')
})
