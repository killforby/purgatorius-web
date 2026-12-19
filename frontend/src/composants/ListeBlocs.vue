<script setup>
// Les blocs du niveau affiche, en liste : la meme chose que la carte
// (CarteCanvas), une ligne par bloc, du plus gros au plus petit. Sur ecran
// etroit, les petits blocs de la carte sont durs a viser au doigt ; sur ecran
// large, ils y sont trop petits pour porter leur nom.
//
// Memes gestes que la carte. Au doigt : un appui choisit le bloc, un second
// sur le meme y entre (voir Carte.vue). A la souris : un clic le choisit, un
// double-clic y entre, Maj+clic ou la touche de commande l'ajoute a la
// selection. Le chevron en bout de ligne y entre directement. Un niveau peut
// compter des milliers de blocs : les lignes sont montrees par tranches.
import { computed, ref, watch } from 'vue';
import { couleurBloc, parRang } from '../couleurs.js';
import { apparence } from '../apparence.js';
import { libelleValeur, valeurMetrique } from '../axes.js';
import { fmtNombre, fmtTaille } from '../format.js';
import { t } from '../i18n.js';
import { ajout, nomCommande } from '../clavier.js';
import { etroit } from '../ecran.js';

const props = defineProps({
  niveau: { type: Object, default: null },
  metrique: { type: String, default: 'taille' },
  choisi: { type: String, default: '' }, // cle du bloc selectionne
  choisis: { type: Array, default: () => [] }, // cles de la selection multiple
  parRang: { type: Boolean, default: false }, // sous-niveau : teintes selon le rang (voir couleurs.js)
  sansEnvoi: { type: Boolean, default: false }, // rien ne part au Purgatoire d'ici : l'aide n'en parle pas
});
const emit = defineEmits(['choisir', 'entrer']);

const TRANCHE = 200;
const limite = ref(TRANCHE);
watch(() => props.niveau, () => { limite.value = TRANCHE; });

const total = computed(() => {
  const n = props.niveau;
  if (!n) return 0;
  return props.metrique === 'nombre' ? n.nombre : n.taille;
});
// Les teintes suivent le rang dans le niveau, comme sur la carte ; l'ordre
// d'affichage, lui, suit la surface choisie (taille ou nombre).
const lignes = computed(() => {
  const noeuds = props.niveau?.noeuds || [];
  // apparence.version : theme ou mode daltonien changes, teintes a recalculer.
  const rang = apparence.version >= 0 && parRang(props.parRang);
  return noeuds
    .map((n, i) => ({ n, v: Math.max(valeurMetrique(n, props.metrique), 0), teinte: couleurBloc(n, rang ? i : -1) }))
    .sort((a, b) => (a.n.autres ? 1 : 0) - (b.n.autres ? 1 : 0) || b.v - a.v);
});
const visibles = computed(() => lignes.value.slice(0, limite.value));
const reste = computed(() => Math.max(0, lignes.value.length - limite.value));

const largeur = (v) => (total.value ? Math.max(2, Math.min(100, (v / total.value) * 100)) : 0) + '%';
// Entrable : ni un message, ni le reste « autres » sans contenu a detailler.
const entrable = (n) => !n.message && props.niveau?.axe !== 'message' && !(n.autres && !n.exclure?.length);
const estChoisi = (n) => n.cle === props.choisi || props.choisis.includes(n.cle);
// Double-clic : a la souris seulement. Au doigt, c'est le second appui qui
// entre (Carte.vue) ; un double appui entrerait deux fois.
function doubleCliquer(n) {
  if (!etroit.value && entrable(n)) emit('entrer', n);
}
// Clic a cote des lignes : plus rien n'est choisi, comme hors des blocs de la
// carte (sauf avec Maj ou la touche de commande : la selection reste).
function cliquerACote(ev) {
  if (!ajout(ev)) emit('choisir', null, false);
}
</script>

<template>
  <div class="cadre-blocs">
    <section class="blocs" :aria-label="t('carte.blocs')" @click.self="cliquerACote">
      <p v-if="!lignes.length" class="vide">{{ t('liste.vide') }}</p>
      <ul v-else>
        <li v-for="l in visibles" :key="l.n.cle" :class="{ choisi: estChoisi(l.n) }">
          <button type="button" class="corps" :aria-pressed="estChoisi(l.n)" @mousedown="ajout($event) && $event.preventDefault()"
            @click="emit('choisir', l.n, ajout($event))" @dblclick="doubleCliquer(l.n)">
            <span class="pastille" :style="{ background: l.teinte }" aria-hidden="true" />
            <span class="textes">
              <span class="nom">{{ libelleValeur(niveau.axe, l.n) }}</span>
              <span class="jauge" aria-hidden="true"><span :style="{ width: largeur(l.v), background: l.teinte }" /></span>
            </span>
            <span class="chiffres mono">
              <span>{{ fmtTaille(l.n.taille) }}</span>
              <span class="sec">{{ t('carte.nbMessages', { n: fmtNombre(l.n.nombre) }) }}</span>
            </span>
          </button>
          <button v-if="entrable(l.n)" type="button" class="entrer" :aria-label="t('tel.ouvrirBloc', { nom: libelleValeur(niveau.axe, l.n) })"
            :title="etroit ? undefined : t('tel.ouvrirBloc', { nom: libelleValeur(niveau.axe, l.n) })" @click="emit('entrer', l.n)">
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>
          </button>
          <span v-else class="entrer" aria-hidden="true" />
        </li>
      </ul>
      <button v-if="reste" type="button" class="btn btn-secondaire suite" @click="limite += TRANCHE">{{ t('tel.suite', { n: fmtNombre(Math.min(reste, TRANCHE)) }) }}</button>
    </section>
    <p class="aide">{{ t(sansEnvoi ? 'liste.aideBlocsLecture' : 'liste.aideBlocs', { cmd: nomCommande }) }}</p>
  </div>
</template>

<style scoped>
.cadre-blocs { height: 100%; display: flex; flex-direction: column; gap: 8px; }
.blocs { flex: 1 1 auto; min-height: 0; box-sizing: border-box; overflow-y: auto; border-radius: 12px; background: var(--carte); box-shadow: inset 0 0 0 1px var(--trait); }
.aide { margin: 0; }
ul { list-style: none; margin: 0; padding: 0; }
li { display: flex; align-items: stretch; min-height: 48px; border-bottom: 1px solid var(--trait); }
li:hover { background: var(--releve); }
li.choisi { background: var(--acc-doux); box-shadow: inset 3px 0 0 var(--acc); }
.corps { flex: 1 1 auto; min-width: 0; display: flex; align-items: center; gap: 12px; padding: 6px 4px 6px 12px; border: 0; background: transparent; color: var(--txt); font: inherit; text-align: left; cursor: pointer; }
.pastille { flex: 0 0 14px; height: 14px; border-radius: 4px; }
.textes { flex: 1 1 auto; min-width: 0; display: flex; flex-direction: column; gap: 6px; }
.nom { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
.jauge { display: block; height: 4px; border-radius: 2px; background: var(--releve); overflow: hidden; }
.jauge span { display: block; height: 100%; border-radius: 2px; }
.chiffres { flex: 0 0 auto; display: flex; flex-direction: column; align-items: flex-end; gap: 2px; font-size: 12px; white-space: nowrap; }
.sec { color: var(--sec); font-size: 11px; }
.entrer { flex: 0 0 40px; display: flex; align-items: center; justify-content: center; padding: 0; border: 0; background: transparent; color: var(--sec); }
button.entrer { cursor: pointer; }
button.entrer:hover { color: var(--txt); }
.vide { margin: 0; padding: 24px; color: var(--sec); }
.suite { display: flex; width: calc(100% - 24px); margin: 12px; min-height: 44px; }

/* Ecran etroit : lignes a la taille du doigt, pas de survol ni d'aide clavier. */
:root[data-etroit] .aide { display: none; }
:root[data-etroit] li { min-height: 60px; }
:root[data-etroit] li:hover { background: transparent; }
:root[data-etroit] li.choisi { background: var(--acc-doux); }
:root[data-etroit] .corps { padding: 8px 4px 8px 12px; }
:root[data-etroit] .entrer { flex-basis: 44px; }
</style>
