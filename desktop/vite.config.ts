import { specRunePanel } from './panel-adapter'
import { defineConfig } from 'vite'
import { fileURLToPath } from 'node:url'
import { readFileSync } from 'node:fs'
const version = (path: string) =>
  JSON.parse(readFileSync(new URL(path, import.meta.url), 'utf8')).version
export default defineConfig({
  define: {
    'import.meta.env.DESKTOP_VERSION': JSON.stringify(version('./package.json')),
    'import.meta.env.WORKFLOW_VERSION': JSON.stringify(version('../package.json')),
  },
  clearScreen: false,
  plugins: [specRunePanel()],
  server: {
    fs: { allow: [fileURLToPath(new URL('..', import.meta.url))] },
    watch: { ignored: ['**/src-tauri/**'] },
  },
  resolve: {
    dedupe: [
      'react',
      'react-dom',
      'pathe',
      '@xyflow/react',
      'markdown-it',
      'markdown-it-cjk-friendly',
      'elkjs',
    ],
  },
  build: { target: ['safari16', 'chrome110', 'firefox115'] },
})
