import '../../css/vue.css';
import { createAlfakit } from '@alfakit/vue';
import Error from './pages/Error.vue';
import Welcome from './pages/Welcome.vue';

// The playground drawn by @alfakit/vue (ALFAKIT_RENDERER=vue): the same panels, with the
// application's own pages in Vue.
void createAlfakit({
    pages: { Error, Welcome },
});
