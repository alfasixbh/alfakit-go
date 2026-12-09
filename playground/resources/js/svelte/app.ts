import '../../css/svelte.css';
import { createAlfakit } from '@alfakit/svelte';
import Error from './pages/Error.svelte';
import Welcome from './pages/Welcome.svelte';

// The playground drawn by @alfakit/svelte (ALFAKIT_RENDERER=svelte): the same panels, with the
// application's own pages in Svelte.
void createAlfakit({
    pages: { Error, Welcome },
});
