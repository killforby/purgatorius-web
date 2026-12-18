<script setup>
// Liste des dossiers d'une boite Outlook, dans le flanc de la carte. La carte
// dessine les dossiers a proportion : un dossier de quelques messages n'y est
// qu'un trait, un dossier vide n'y est pas. Ici chacun a sa ligne, avec ce
// que la carte en montre (nombre et taille, memes filtres) ; un clic entre
// dans le dossier. Les dossiers vides sont grises. Le titre replie la liste
// (memorise dans ce navigateur integre ; facultatif).
import { computed, ref, watch } from 'vue';
import { t } from '../i18n.js';
import { fmtNombre, fmtTaille } from '../format.js';
import { libelleDossier } from '../axes.js';

const props = defineProps({
  lignes: { type: Array, required: true }, // [{ dossier, role, nombre, taille }]
  actif: { type: String, default: '' }, // dossier dans lequel la carte est entree
  // Nombre de messages que « Vider les indesirables » supprimerait (hors
  // filtres de la carte) ; 0 : le bouton n'est pas montre.
  vidable: { type: Number, default: 0 },
  // De meme pour « Vider la corbeille ».
  vidableCorbeille: { type: Number, default: 0 },
});
// vider(role) : 'indesirables' ou 'corbeille'.
const emit = defineEmits(['choisir', 'vider']);

function lirePref() { try { return localStorage.getItem('purgatorius.dossiers') !== '0'; } catch (_) { return true; } }
const ouvert = ref(lirePref());
watch(ouvert, (v) => { try { localStorage.setItem('purgatorius.dossiers', v ? '1' : '0'); } catch (_) { /* facultatif */ } });

// Ordre d'Outlook : les dossiers par defaut d'abord, puis les autres par nom.
const ORDRE = ['reception', 'indesirables', 'brouillons', 'envoyes', 'corbeille', 'archive', 'sortie'];
const rang = (l) => { const i = ORDRE.indexOf(l.role); return i < 0 ? ORDRE.length : i; };
const triees = computed(() => [...props.lignes].sort((a, b) => rang(a) - rang(b) || a.dossier.localeCompare(b.dossier)));
// Le courrier indesirable et la corbeille eux-memes (pas leurs sous-dossiers) :
// les lignes qui portent un bouton de vidage.
function racine(role) {
  return props.lignes.filter((l) => l.role === role).map((l) => l.dossier).sort((a, b) => a.length - b.length || a.localeCompare(b))[0] || '';
}
const indesirables = computed(() => racine('indesirables'));
const corbeille = computed(() => racine('corbeille'));
// Role dont la ligne porte un bouton de vidage ('' : aucun bouton).
function aVider(l) {
  if (props.vidable > 0 && l.dossier === indesirables.value) return 'indesirables';
  if (props.vidableCorbeille > 0 && l.dossier === corbeille.value) return 'corbeille';
  return '';
}
const titreVidage = (role) => t(role === 'corbeille' ? 'vidageCorb.titre' : 'vidageInd.titre');
</script>

<template>
  <section class="dossiers">
    <h2>
      <button type="button" class="titre" :aria-expanded="ouvert" aria-controls="liste-dossiers" @click="ouvert = !ouvert">
        <span id="titre-dossiers">{{ t('dossiers.titre') }}</span>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" :class="{ replie: !ouvert }"><path d="M6 9l6 6 6-6" /></svg>
      </button>
    </h2>
    <ul v-show="ouvert" id="liste-dossiers" aria-labelledby="titre-dossiers">
      <li v-for="l in triees" :key="l.dossier">
        <button type="button" :class="{ actif: l.dossier === actif }" :disabled="!l.nombre" :aria-current="l.dossier === actif ? 'true' : undefined" @click="emit('choisir', l.dossier)">
          <span class="nom">{{ libelleDossier(l.dossier) }}</span>
          <span class="compte">{{ l.nombre ? fmtNombre(l.nombre) + ' · ' + fmtTaille(l.taille) : t('dossiers.vide') }}</span>
        </button>
        <button v-if="aVider(l)" type="button" class="vider" aria-haspopup="dialog" :title="titreVidage(aVider(l))" :aria-label="titreVidage(aVider(l))" @click="emit('vider', aVider(l))">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 7h16" /><path d="M9 7V4.5h6V7" /><path d="M6.5 7l1 13h9l1-13" /><path d="M10 11.5l4 4" /><path d="M14 11.5l-4 4" /></svg>
        </button>
      </li>
    </ul>
  </section>
</template>

<style scoped>
h2 { margin: 0 0 4px; padding: 0; font-size: 13px; font-weight: 500; color: var(--muet); }
ul { list-style: none; margin: 0; padding: 0; }
li { display: flex; align-items: flex-start; gap: 2px; }
li > button:first-child { flex: 1 1 auto; min-width: 0; }
.vider { flex: 0 0 auto; width: 28px; padding: 0; align-items: center; justify-content: center; color: var(--sec); }
.vider:hover:not(:disabled) { color: var(--erreur); }
.titre { justify-content: space-between; align-items: center; min-height: 24px; color: var(--muet); font-weight: 500; }
.titre svg { flex: 0 0 auto; transition: transform 0.15s; }
.titre svg.replie { transform: rotate(-90deg); }
button { display: flex; align-items: baseline; gap: 6px; width: 100%; min-height: 28px; padding: 4px 8px; border: 0; border-radius: 6px; background: transparent; color: var(--txt); font-size: 13px; text-align: left; cursor: pointer; }
button:hover:not(:disabled) { background: var(--releve); }
button.actif { background: var(--releve); font-weight: 500; }
button:disabled { color: var(--muet); cursor: default; }
/* Un nom long passe a la ligne : rien n'est coupe, pas besoin d'infobulle. */
.nom { flex: 1 1 auto; min-width: 0; overflow-wrap: anywhere; }
.compte { flex: 0 0 auto; font-size: 12px; font-variant-numeric: tabular-nums; color: var(--sec); }
button:disabled .compte { color: var(--muet); }
/* Ecran etroit : lignes a la taille du doigt. */
:root[data-etroit] button { min-height: 40px; align-items: center; font-size: 14px; }
:root[data-etroit] .vider { width: 40px; }
</style>
