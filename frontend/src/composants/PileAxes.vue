<script setup>
// Pile d'axes de regroupement : reordonnable par glisser-deposer (ou par les
// fleches, au clavier), retrait, ajout et prereglages.
//
// « Ajouter un axe » deplie ses choix dans la colonne meme, pas dans une
// liste deroulante du systeme : celle-ci s'ouvre vers le bas sans regarder la
// place qui reste, et ses derniers choix sortaient de l'ecran quand la pile
// est en bas de la colonne.
import { computed, nextTick, ref, watch } from 'vue';
import { AXES } from '../axes.js';
import { t } from '../i18n.js';

// disponibles : axes proposes pour le compte affiche (voir axesPour).
// sansTitre : la pile est dans une section qui porte deja son titre.
const props = defineProps({ modelValue: { type: Array, required: true }, disponibles: { type: Array, default: () => AXES }, sansTitre: { type: Boolean, default: false } });
// deplie : les choix viennent d'etre deplies (la colonne peut defiler pour
// les montrer).
const emit = defineEmits(['update:modelValue', 'deplie']);

const traine = ref(-1);
const ouvert = ref(false);
const bascule = ref(null);
const restants = computed(() => props.disponibles.filter((a) => !props.modelValue.includes(a)));

function maj(liste) { emit('update:modelValue', liste); }
function retirer(i) { if (props.modelValue.length > 1) maj(props.modelValue.filter((_, j) => j !== i)); }
function deplacer(de, vers) {
  if (vers < 0 || vers >= props.modelValue.length || de === vers) return;
  const l = [...props.modelValue];
  const [x] = l.splice(de, 1);
  l.splice(vers, 0, x);
  maj(l);
}
async function basculer() {
  ouvert.value = !ouvert.value;
  if (!ouvert.value) return;
  await nextTick();
  emit('deplie');
}
function ajouter(axe) {
  ouvert.value = false;
  maj([...props.modelValue, axe]);
  // Le choix clique disparait : le focus revient sur « Ajouter un axe ».
  nextTick(() => bascule.value?.focus());
}
// Plus rien a ajouter : la liste se referme avec son bouton.
watch(restants, (r) => { if (!r.length) ouvert.value = false; });
function deposer(i) { deplacer(traine.value, i); traine.value = -1; }
</script>

<template>
  <section class="pile">
    <h2 v-if="!sansTitre">{{ t('axes.titre') }}</h2>
    <ol>
      <li v-for="(a, i) in modelValue" :key="a" draggable="true" :class="{ traine: traine === i }"
        @dragstart="traine = i" @dragend="traine = -1" @dragover.prevent @drop.prevent="deposer(i)">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true" class="poignee"><path d="M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01" /></svg>
        <span class="mono rang">{{ i + 1 }}</span>
        <span class="nom">{{ t('axe.' + a) }}</span>
        <button type="button" class="icone" :aria-label="t('axes.monter', { axe: t('axe.' + a) })" :disabled="i === 0" @click="deplacer(i, i - 1)">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 15l6-6 6 6" /></svg>
        </button>
        <button type="button" class="icone" :aria-label="t('axes.retirer', { axe: t('axe.' + a) })" :disabled="modelValue.length === 1" @click="retirer(i)">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="M7 7l10 10M17 7L7 17" /></svg>
        </button>
      </li>
      <li class="feuille"><span class="poignee-vide" /><span class="mono rang">{{ modelValue.length + 1 }}</span><span class="nom">{{ t('axe.message') }}</span></li>
    </ol>
    <div v-if="restants.length" class="ajout">
      <button ref="bascule" type="button" class="bascule" :aria-expanded="ouvert" aria-controls="axes-restants" @click="basculer">
        <span>{{ t('axes.ajouter') }}</span>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" :class="{ replie: !ouvert }"><path d="M6 9l6 6 6-6" /></svg>
      </button>
      <ul v-show="ouvert" id="axes-restants" :aria-label="t('axes.ajouter')">
        <li v-for="a in restants" :key="a"><button type="button" class="choix" @click="ajouter(a)">{{ t('axe.' + a) }}</button></li>
      </ul>
    </div>
  </section>
</template>

<style scoped>
.pile { display: flex; flex-direction: column; gap: 8px; }
h2 { margin: 0; padding: 0 8px; font-size: 13px; font-weight: 500; color: var(--muet); }
ol { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; }
li { display: flex; align-items: center; gap: 8px; min-height: 36px; padding: 0 4px 0 8px; border-radius: 8px; background: var(--carte); box-shadow: inset 0 0 0 1px var(--trait); font-size: 14px; cursor: grab; }
li.traine { opacity: 0.5; }
li.feuille { background: transparent; color: var(--muet); cursor: default; }
.poignee { color: var(--muet); flex-shrink: 0; }
.poignee-vide { width: 16px; }
.rang { font-size: 12px; color: var(--muet); }
.nom { flex-grow: 1; }
.icone { display: inline-flex; align-items: center; justify-content: center; width: 28px; height: 28px; border: 0; border-radius: 6px; background: transparent; color: var(--muet); padding: 0; }
.icone:hover:not(:disabled) { background: var(--releve); color: var(--txt); }
.icone:disabled { opacity: 0.3; }
.ajout { display: flex; flex-direction: column; gap: 4px; }
.bascule { display: flex; align-items: center; justify-content: space-between; gap: 8px; font: inherit; width: 100%; min-height: 36px; padding: 0 8px; border-radius: 8px; border: 1px solid var(--champ-bord); background: var(--carte); color: var(--sec); font-size: 14px; text-align: left; cursor: pointer; }
.bascule:hover { color: var(--txt); }
.bascule svg { flex: 0 0 auto; transition: transform 0.15s; }
.bascule svg.replie { transform: rotate(-90deg); }
.ajout ul { list-style: none; margin: 0; padding: 4px; display: flex; flex-direction: column; gap: 2px; border-radius: 8px; background: var(--carte); box-shadow: inset 0 0 0 1px var(--trait); }
.ajout li { display: block; min-height: 0; padding: 0; border-radius: 0; background: transparent; box-shadow: none; cursor: default; }
.choix { display: block; font: inherit; width: 100%; min-height: 32px; padding: 4px 8px; border: 0; border-radius: 6px; background: transparent; color: var(--txt); font-size: 14px; text-align: left; cursor: pointer; }
.choix:hover { background: var(--releve); }
/* Ecran etroit : lignes et boutons a la taille du doigt. */
:root[data-etroit] li { min-height: 44px; }
:root[data-etroit] .icone { width: 36px; height: 36px; }
:root[data-etroit] .bascule, :root[data-etroit] .choix { min-height: 44px; }
:root[data-etroit] .ajout li { min-height: 0; }
</style>
