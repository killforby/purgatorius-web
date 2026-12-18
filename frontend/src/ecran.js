// Ecran etroit : telephone, tablette tenue debout, fenetre de navigateur
// reduite. L'interface y passe en une colonne (colonne de gauche en tiroir,
// detail en plein ecran, actions en bas ; voir Carte.vue et etroit.css).
//
// Une seule source : cette requete. Elle pose data-etroit sur la racine du
// document, que les feuilles de style lisent, et tient a jour « etroit », que
// les composants lisent. La fenetre de l'application de bureau ne descend pas
// sous 900 px de large (internal/app/fenetre.go) : elle n'est jamais etroite.
import { ref } from 'vue';

// Large d'au plus 820 px, ou telephone tenu couche (peu de hauteur, ecran
// tactile).
export const REQUETE_ETROIT = '(max-width: 820px), (max-height: 480px) and (pointer: coarse)';

export const etroit = ref(false);

const requete = typeof window !== 'undefined' && window.matchMedia ? window.matchMedia(REQUETE_ETROIT) : null;

function appliquer() {
  etroit.value = !!requete?.matches;
  const racine = document.documentElement;
  if (etroit.value) racine.dataset.etroit = '1'; else delete racine.dataset.etroit;
}

if (requete) {
  requete.addEventListener('change', appliquer);
  appliquer();
}
