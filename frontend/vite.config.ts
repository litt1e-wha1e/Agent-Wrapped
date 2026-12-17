import { defineConfig } from 'vite'
export default defineConfig({
  base: './',
  build: { target: 'es2022', sourcemap: false },
  plugins: [
    {
      name: 'dev-only-hmr',
      apply: 'serve',
      transformIndexHtml(html) {
        return html.replace("connect-src 'self';", "connect-src 'self' ws://127.0.0.1:*;")
      },
    },
  ],
})
