import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

// The Go backend serves /api. In development Vite proxies to it.
const devBackendURL = process.env['DEV_BACKEND_URL'] || 'http://localhost:3000';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			preprocess: vitePreprocess(),
			adapter: adapter({
				// The Go binary embeds this folder.
				pages: process.env['BUILD_PATH'] ?? '../backend/frontend/dist',
				fallback: 'index.html',
				precompress: false
			})
		})
	],
	server: {
		proxy: {
			'/api': { target: devBackendURL, changeOrigin: true }
		}
	}
});
