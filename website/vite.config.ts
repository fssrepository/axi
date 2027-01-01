import { readFileSync } from 'node:fs'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

const bundled = [
  'react', 'react-dom', 'scheduler', 'lucide-react',
  '@fontsource-variable/inter', '@fontsource/ibm-plex-mono',
]

export default defineConfig({
  base: './',
  plugins: [
    react(),
    {
      name: 'website-licenses',
      generateBundle() {
        const source = bundled.map(name =>
          name + '\n\n' + readFileSync('node_modules/' + name + '/LICENSE', 'utf8')
        ).join('\n\n')
        this.emitFile({ type: 'asset', fileName: 'licenses.txt', source })
      },
    },
  ],
})
