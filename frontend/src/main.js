// web.js en premier : hors de la fenetre de l'application (version web), il
// pose ce que les autres modules attendent pour joindre le moteur.
import './web.js';
// Ecran etroit (telephone) : pose avant le premier affichage.
import './ecran.js';
import { createApp } from 'vue';
import '@fontsource-variable/inter';
import '@fontsource/ibm-plex-mono/400.css';
import '@fontsource/ibm-plex-mono/500.css';
import './style.css';
import './etroit.css';
import App from './App.vue';

createApp(App).mount('#app');
