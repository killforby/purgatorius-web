<script setup>
// Recherche par mots, au-dessus de la carte. Le champ est un filtre de plus :
// la carte, la liste des dossiers et la liste des messages ne montrent que
// les messages retenus. La recherche rapide lit le cache (objet, expediteur,
// destinataire), sans connexion. Un bouton demande en plus au serveur de
// chercher dans le texte des mails (dossier par dossier pour une boite a
// dossiers, dans « Tous les messages » pour Gmail) ; ses resultats s'ajoutent
// a ceux de la recherche rapide.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import { OublierRechercheTexte, RechercherTexteOutlook, TotauxRecherche } from '../../wailsjs/go/app/App';
import { t } from '../i18n.js';
import { courant, tf } from '../fournisseurs.js';
import { fmtNombre, fmtTaille } from '../format.js';
import { libelleDossier } from '../axes.js';
import { texteErreurSynchro } from '../erreurs.js';

const props = defineProps({
  compteId: { type: String, required: true },
  microsoft: { type: Boolean, default: false }, // recherche dans le texte proposee
  modelValue: { type: String, default: '' }, // mots appliques a la carte
  texte: { type: Boolean, default: false }, // resultats de la recherche dans le texte reunis
  boite: { type: String, default: '' },
  lecture: { type: String, default: '' },
  libelle: { type: String, default: '' }, // filtre par libelle de la carte (boite Gmail)
  version: { type: Number, default: 0 }, // change quand la carte change (envoi au Purgatoire, synchro)
  ailleurs: { type: Boolean, default: false }, // la carte n'est pas a la racine : proposer d'y revenir
});
const emit = defineEmits(['update:modelValue', 'update:texte', 'racine']);

const saisie = ref(props.modelValue);
const totaux = ref(null);
const etat = ref('repos'); // recherche dans le texte : repos | encours | fait | erreur
const avancement = ref(null); // { dossier, faits, total }
const bilan = ref(null); // resultat de la recherche dans le texte
const erreur = ref('');
let minuterie = 0;
let demande = 0; // seule la derniere recherche dans le texte compte
let jetonTotaux = 0;

function appliquer(v) {
  clearTimeout(minuterie);
  const mots = v.trim();
  if (mots !== props.modelValue) emit('update:modelValue', mots);
}
// Au fil de la frappe, apres une courte pause.
function saisir() {
  clearTimeout(minuterie);
  minuterie = setTimeout(() => appliquer(saisie.value), 300);
}
function effacer() {
  saisie.value = '';
  appliquer('');
}

// Abandon de la recherche dans le texte : arret si elle tourne, resultats
// rendus. La carte revient a la recherche rapide.
function abandonner(compte = props.compteId) {
  demande++;
  if (etat.value !== 'repos') OublierRechercheTexte(compte).catch(() => {});
  etat.value = 'repos';
  avancement.value = null;
  bilan.value = null;
  erreur.value = '';
  if (props.texte) emit('update:texte', false);
}

// D'autres mots, ou un autre compte : la recherche dans le texte ne vaut plus.
watch(() => props.modelValue, (v) => {
  if (v.trim() !== saisie.value.trim()) saisie.value = v;
  abandonner();
});
watch(() => props.compteId, (_, avant) => abandonner(avant));

async function chargerTotaux() {
  const n = ++jetonTotaux;
  if (!props.modelValue) { totaux.value = null; return; }
  try {
    const r = await TotauxRecherche(props.compteId, props.boite, props.lecture, props.modelValue, props.libelle);
    if (n === jetonTotaux) totaux.value = r;
  } catch (_) {
    if (n === jetonTotaux) totaux.value = null; // la carte signale deja ses erreurs
  }
}
watch(() => [props.compteId, props.modelValue, props.texte, props.boite, props.lecture, props.libelle, props.version], chargerTotaux, { immediate: true });

function texteErreur(r) {
  if (r.code === 'recherche_impossible') return tf('recherche.impossible');
  if (r.code === 'ms_limite') return t('apercu.limite');
  return texteErreurSynchro(courant, r.code, r.detail);
}

async function chercherTexte() {
  const n = ++demande;
  const compte = props.compteId;
  etat.value = 'encours';
  avancement.value = null;
  bilan.value = null;
  erreur.value = '';
  try {
    const r = await RechercherTexteOutlook(compte, props.modelValue);
    if (n !== demande) return;
    if (r.ok) {
      bilan.value = r;
      etat.value = 'fait';
      emit('update:texte', true);
    } else if (r.code === 'annulee') {
      etat.value = 'repos';
    } else {
      erreur.value = texteErreur(r);
      etat.value = 'erreur';
    }
  } catch (e) {
    if (n !== demande) return;
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

const plus = computed(() => (totaux.value ? Math.max(0, totaux.value.nombre - totaux.value.rapideNombre) : 0));
const texteAvancement = computed(() => {
  const a = avancement.value;
  if (!a || !a.dossier) return tf('recherche.connexion');
  return tf('recherche.encours', { dossier: libelleDossier(a.dossier), i: fmtNombre(a.faits + 1), n: fmtNombre(a.total) });
});

let desabonner = null;
onMounted(() => {
  desabonner = EventsOn('recherche:progression', (ev) => {
    if (ev && ev.compte === props.compteId && etat.value === 'encours') avancement.value = ev;
  });
});
onBeforeUnmount(() => {
  clearTimeout(minuterie);
  if (desabonner) desabonner();
  demande++;
  if (etat.value !== 'repos') OublierRechercheTexte(props.compteId).catch(() => {});
});
</script>

<template>
  <section class="recherche" role="search" :aria-label="t('recherche.champ')">
    <div class="champ">
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="6.5" /><path d="M16 16l4.5 4.5" /></svg>
      <input v-model="saisie" type="text" :aria-label="t('recherche.champ')" :placeholder="t('recherche.exemple')" autocomplete="off" spellcheck="false" maxlength="200"
        @input="saisir" @keydown.enter.prevent="appliquer(saisie)" @keydown.esc.stop="effacer" />
      <button v-if="saisie" type="button" class="effacer" :aria-label="t('recherche.effacer')" :title="t('recherche.effacer')" @click="effacer">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
      </button>
    </div>
    <div v-if="modelValue && totaux" class="resume">
      <p class="compte" role="status">
        <template v-if="!totaux.nombre">{{ t('recherche.aucun') }}</template>
        <template v-else>
          <span class="mono">{{ t(totaux.nombre > 1 ? 'recherche.resultat' : 'recherche.resultat1', { n: fmtNombre(totaux.nombre), taille: fmtTaille(totaux.taille) }) }}</span>
          <template v-if="!totaux.texte"> {{ t('recherche.portee') }}</template>
        </template>
        <template v-if="totaux.texte">
          <span class="puce">{{ t('recherche.rapide', { n: fmtNombre(totaux.rapideNombre) }) }}</span>
          <span class="puce texte">{{ plus ? t('recherche.dansTexte', { n: fmtNombre(plus) }) : t('recherche.dansTexte0') }}</span>
        </template>
        <button v-if="ailleurs && totaux.nombre" type="button" class="lien" @click="emit('racine')">{{ t('recherche.toutVoir') }}</button>
      </p>
      <template v-if="microsoft">
        <span v-if="etat === 'encours'" class="encours">
          <span class="aide" role="status">{{ texteAvancement }}</span>
          <button type="button" class="btn btn-secondaire petit" @click="abandonner()">{{ t('recherche.arreter') }}</button>
        </span>
        <button v-else-if="etat !== 'fait'" type="button" class="btn btn-secondaire petit" @click="chercherTexte">{{ t('recherche.texte') }}</button>
      </template>
    </div>
    <p v-if="etat === 'erreur'" class="erreur" role="alert">{{ erreur }}</p>
    <template v-if="etat === 'fait' && bilan">
      <p v-if="bilan.sansAccents" class="aide">{{ tf('recherche.sansAccents', { mots: bilan.mots }) }}</p>
      <p v-if="courant.fournisseur === 'gmail' || courant.rebut" class="aide">{{ t('recherche.gmailMots') }}</p>
      <p v-if="bilan.ignores" class="aide">{{ tf(bilan.ignores > 1 ? 'recherche.ignores' : 'recherche.ignores1', { n: fmtNombre(bilan.ignores) }) }}</p>
    </template>
  </section>
</template>

<style scoped>
.recherche { display: flex; flex-direction: column; gap: 8px; min-width: 0; flex-shrink: 0; }
p { margin: 0; }
.champ { display: flex; align-items: center; gap: 8px; height: 36px; padding: 0 10px; border-radius: 8px; background: var(--carte); box-shadow: inset 0 0 0 1px var(--champ-bord, var(--trait)); color: var(--muet); }
.champ:focus-within { box-shadow: inset 0 0 0 1px var(--acc), 0 0 0 3px var(--acc-doux); }
.champ svg { flex: 0 0 auto; }
input { flex: 1 1 auto; min-width: 0; height: 100%; padding: 0; border: 0; outline: 0; background: transparent; color: var(--txt); font: inherit; font-size: 14px; }
input::placeholder { color: var(--muet); }
.effacer { display: inline-flex; align-items: center; justify-content: center; width: 24px; height: 24px; padding: 0; border: 0; border-radius: 6px; background: transparent; color: var(--sec); cursor: pointer; }
.effacer:hover { background: var(--releve); color: var(--txt); }
.resume { display: flex; align-items: center; justify-content: space-between; gap: 8px 16px; flex-wrap: wrap; min-height: 32px; }
.compte { display: flex; align-items: center; gap: 4px 8px; flex-wrap: wrap; font-size: 13px; color: var(--sec); }
.compte .mono { color: var(--txt); }
.puce { padding: 2px 8px; border-radius: 6px; background: var(--releve); font-size: 12px; }
.puce.texte { background: var(--acc-doux); color: var(--acc); }
.encours { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.petit { min-height: 32px; padding: 0 12px; font-size: 13px; }
.lien { padding: 0; border: 0; background: none; color: var(--sec); font-size: 13px; text-decoration: underline; cursor: pointer; }
.lien:hover { color: var(--txt); }
.erreur { font-size: 13px; color: var(--erreur); }
</style>
