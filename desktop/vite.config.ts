import { specRunePanel } from './panel-adapter'
import { defineConfig } from 'vite'
import { fileURLToPath } from 'node:url'
export default defineConfig({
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
