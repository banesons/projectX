import tailwindcss from '@tailwindcss/vite';
import { sveltekit } from '@sveltejs/kit/vite';
import type { HttpProxy, ProxyOptions } from 'vite';
import { defineConfig } from 'vite';

const apiProxyTarget = 'http://127.0.0.1:8080';

const apiProxy: ProxyOptions = {
	target: apiProxyTarget,
	changeOrigin: false,
	ws: false,
	configure: (proxy: HttpProxy.Server) => {
		// Prevent response buffering so SSE streams (/v1/gate/notifications/stream) flush immediately.
		proxy.on('proxyRes', (proxyRes) => {
			const contentType = String(proxyRes.headers['content-type'] ?? '');
			if (contentType.includes('text/event-stream')) {
				proxyRes.headers['cache-control'] = 'no-cache, no-transform';
				proxyRes.headers['x-accel-buffering'] = 'no';
			}
		});
	}
};

export default defineConfig({
	plugins: [tailwindcss(), sveltekit()],
	server: {
		host: true,
		allowedHosts: true,
		proxy: {
			'/api': apiProxy,
			'/v1': apiProxy,
			'/healthz': apiProxy,
			'/readyz': apiProxy
		}
	}
});
