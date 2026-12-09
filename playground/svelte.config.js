import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

// @alfakit/svelte ships its components as TypeScript Svelte files.
export default {
    preprocess: vitePreprocess({ script: true }),
};
