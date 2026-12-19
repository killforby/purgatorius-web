<script setup>
// Fenetre « Signaler a Signal Spam » : les messages choisis partent en entier
// chez Signal Spam (signal-spam.fr), la plateforme francaise de signalement
// des mails indesirables et frauduleux, sous le compte Signal Spam que la
// personne a enregistre dans les reglages.
//
// Avant : ce qui partira (expediteur, objet, taille de chaque message) et a
// qui. Apres : ce que le service a accepte, ce qui n'a pas pu partir et
// pourquoi. Le signalement ne fait que lire la boite. Deux suites, a cocher
// avant de confirmer et seulement pour une boite ou l'application peut
// ecrire : mettre au courrier indesirable ce que le service a accepte, et
// bloquer les expediteurs (non coche d'office : un mail frauduleux imite
// souvent l'adresse d'un organisme dont on recoit de vrais mails).
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import { ApercuBlocageOutlook, ApercuIndesirablesOutlook, ApercuSignalement, BloquerExpediteursOutlook, MettreEnIndesirablesOutlook, SignalerMessages } from '../../wailsjs/go/app/App';
import { t } from '../i18n.js';
import { tf } from '../fournisseurs.js';
import { fmtNombre, fmtTaille } from '../format.js';
import { texteErreurAction } from '../erreurs.js';

const props = defineProps({
  compteId: { type: String, required: true },
  uids: { type: Array, required: true }, // messages choisis (numeros du cache)
  ecrit: { type: Boolean, default: false }, // l'application peut ecrire dans cette boite
});
// change(n) : la boite a change (n messages partis au courrier indesirable) ;
// reglages : ouvrir les reglages, pour y saisir le compte Signal Spam.
const emit = defineEmits(['fermer', 'change', 'reglages']);

const boite = ref(null);
const etat = ref('chargement'); // chargement | pret | encours | fait | erreur
const erreur = ref('');
const apercu = ref(null); // { configure, identifiant, nombre, max, taille, lignes, tropGros }
const indesirables = ref(true);
const bloquer = ref(false);
const avancement = ref(null); // { faits, total }
const bilan = ref(null); // { code, detail, acceptes, issues }
const suite = ref({ deplaces: -1, bloques: -1, erreur: '' });
const occupe = computed(() => etat.value === 'chargement' || etat.value === 'encours');
const signalable = computed(() => !!apercu.value && apercu.value.configure && apercu.value.nombre > 0 && apercu.value.nombre <= apercu.value.max);

async function charger() {
  etat.value = 'chargement';
  erreur.value = '';
  try {
    const ap = await ApercuSignalement(props.compteId, props.uids);
    apercu.value = { ...ap, lignes: ap.lignes || [] };
    etat.value = 'pret';
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

// Les suites cochees, pour ce que le service a accepte. Le blocage d'abord :
// il lit les expediteurs dans la carte, d'ou les messages deplaces sortent.
async function suites(acceptes) {
  const s = { deplaces: -1, bloques: -1, erreur: '' };
  try {
    if (bloquer.value) {
      const ap = await ApercuBlocageOutlook(props.compteId, acceptes);
      const nouveaux = (ap.lignes || []).filter((l) => !l.deja).map((l) => l.adresse);
      s.bloques = nouveaux.length ? await BloquerExpediteursOutlook(props.compteId, nouveaux) : 0;
    }
    if (indesirables.value) {
      const ap = await ApercuIndesirablesOutlook(props.compteId, acceptes);
      s.deplaces = 0;
      if (ap.nombre) {
        const r = await MettreEnIndesirablesOutlook(props.compteId, acceptes, ap.nombre);
        s.deplaces = r.deplaces || 0;
        if (r.code) s.erreur = texteErreurAction(r.code, r.detail);
      }
    }
  } catch (e) {
    s.erreur = String(e);
  }
  suite.value = s;
  if (s.deplaces > 0) emit('change', s.deplaces);
}

async function signaler() {
  if (occupe.value || !signalable.value) return;
  etat.value = 'encours';
  erreur.value = '';
  avancement.value = null;
  try {
    const r = await SignalerMessages(props.compteId, props.uids, apercu.value.nombre);
    if (r.code === 'ecart') {
      // La carte a change depuis l'affichage : rien n'est parti, la fenetre
      // montre ce qu'il en est maintenant.
      await charger();
      erreur.value = t('signalement.ecart');
      return;
    }
    bilan.value = { ...r, acceptes: r.acceptes || [], issues: r.issues || [] };
    if (r.code) erreur.value = texteErreurAction(r.code, r.detail);
    if (props.ecrit && bilan.value.acceptes.length && (indesirables.value || bloquer.value)) await suites(bilan.value.acceptes);
    etat.value = 'fait';
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

// Ce qui n'est pas parti, par raison : [{ cle, n, detail }].
const RAISONS = ['absent', 'different', 'trop_gros', 'illisible'];
const manques = computed(() => {
  const b = bilan.value;
  if (!b) return [];
  const par = new Map();
  for (const i of b.issues) {
    if (i.ok) continue;
    const cle = RAISONS.includes(i.code) ? i.code : 'refuse';
    // Le refus qui a arrete le signalement est deja dit par l'erreur d'ensemble.
    const detail = cle === 'refuse' && i.code !== b.code ? texteErreurAction(i.code, i.detail) : '';
    const k = cle + '|' + detail;
    par.set(k, { cle, detail, n: (par.get(k)?.n || 0) + 1 });
  }
  return [...par.values()];
});
const nonTentes = computed(() => (bilan.value && apercu.value ? Math.max(0, apercu.value.nombre - bilan.value.issues.length) : 0));
function pluriel(cle, n, params) { return tf(n > 1 ? cle : cle + '1', { n: fmtNombre(n), ...params }); }

function fermer() { if (!occupe.value) emit('fermer'); }
// Tant que la fenetre est ouverte, elle a le clavier. Echap ferme ; Tab reste
// dans la fenetre.
function touche(ev) {
  if (ev.key === 'Escape') { ev.stopPropagation(); ev.preventDefault(); fermer(); return; }
  if (ev.key !== 'Tab' || !boite.value) return;
  const cibles = [...boite.value.querySelectorAll('button:not([disabled]), input:not([disabled])')];
  const actif = document.activeElement;
  const dedans = boite.value.contains(actif);
  if (!cibles.length) { ev.preventDefault(); boite.value.focus(); return; }
  const premier = cibles[0];
  const dernier = cibles[cibles.length - 1];
  if (ev.shiftKey && (!dedans || actif === premier || actif === boite.value)) { ev.preventDefault(); dernier.focus(); }
  else if (!ev.shiftKey && (!dedans || actif === dernier)) { ev.preventDefault(); premier.focus(); }
}
watch(etat, async () => {
  await nextTick();
  if (boite.value && !boite.value.contains(document.activeElement)) boite.value.focus();
});

let desabonner = null;
onMounted(async () => {
  desabonner = EventsOn('signalement:progression', (ev) => {
    if (ev && ev.compte === props.compteId && etat.value === 'encours') avancement.value = ev;
  });
  document.addEventListener('keydown', touche, true);
  charger();
  await nextTick();
  boite.value?.focus();
});
onBeforeUnmount(() => {
  document.removeEventListener('keydown', touche, true);
  if (desabonner) desabonner();
});
</script>

<template>
  <div class="voile" @pointerdown.self="fermer">
    <div ref="boite" class="fenetre" role="dialog" aria-modal="true" aria-labelledby="titre-signalement" tabindex="-1" :aria-busy="occupe">
      <h2 id="titre-signalement">{{ t('signalement.titre') }}</h2>
      <div class="contenu">
        <p v-if="etat === 'chargement'" class="aide" role="status">{{ t('signalement.lecture') }}</p>

        <!-- Avant : ce qui partira -->
        <template v-else-if="etat === 'pret' && apercu">
          <template v-if="!apercu.configure">
            <p class="question">{{ t('signalement.sansCompte') }}</p>
            <p class="aide">{{ t('signalement.sansCompteAide') }}</p>
          </template>
          <p v-else-if="apercu.nombre > apercu.max" class="question">{{ t('signalement.trop', { n: fmtNombre(apercu.nombre), max: fmtNombre(apercu.max) }) }}</p>
          <p v-else-if="!apercu.nombre" class="question">{{ t('signalement.rien') }}</p>
          <template v-else>
            <p class="question">{{ pluriel('signalement.question', apercu.nombre) }}</p>
            <ul class="messages">
              <li v-for="l in apercu.lignes" :key="l.uid">
                <div class="qui">
                  <span class="nom">{{ l.nom || l.expediteur || t('signalement.sansExpediteur') }}</span>
                  <span v-if="l.nom" class="adresse">{{ l.expediteur }}</span>
                  <span class="mono sec">{{ fmtTaille(l.taille) }}</span>
                </div>
                <p class="objet">{{ l.objet || t('carte.sansObjet') }}</p>
              </li>
            </ul>
            <ul class="notes">
              <li>{{ pluriel('signalement.note.entier', apercu.nombre, { identifiant: apercu.identifiant }) }}</li>
              <li>{{ t('signalement.note.boite') }}</li>
              <li v-if="apercu.tropGros">{{ pluriel('signalement.note.tropGros', apercu.tropGros) }}</li>
            </ul>
            <div v-if="ecrit" class="suites">
              <label class="choix"><input v-model="indesirables" type="checkbox"> {{ tf('signalement.indesirables') }}</label>
              <label class="choix"><input v-model="bloquer" type="checkbox"> {{ t(apercu.nombre > 1 ? 'signalement.bloquer' : 'signalement.bloquer1') }}</label>
              <p class="aide retrait">{{ t('signalement.bloquerAide') }}</p>
            </div>
          </template>
        </template>

        <p v-else-if="etat === 'encours'" class="aide" role="status">{{ avancement?.total ? t('signalement.encours', { faits: fmtNombre(avancement.faits), total: fmtNombre(avancement.total) }) : t('signalement.envoi') }}</p>

        <!-- Apres : ce que le service a accepte -->
        <template v-else-if="etat === 'fait' && bilan">
          <p class="question" role="status">{{ bilan.acceptes.length ? pluriel('signalement.fait', bilan.acceptes.length) : t('signalement.fait0') }}</p>
          <ul class="notes">
            <li v-for="m in manques" :key="m.cle + m.detail">{{ pluriel('signalement.issue.' + m.cle, m.n) }}<template v-if="m.detail">. {{ m.detail }}</template></li>
            <li v-if="nonTentes">{{ pluriel('signalement.nonTentes', nonTentes) }}</li>
            <li v-if="suite.bloques > 0">{{ pluriel('signalement.suite.bloques', suite.bloques) }}</li>
            <li v-if="suite.deplaces > 0">{{ pluriel('signalement.suite.indesirables', suite.deplaces) }}</li>
            <li v-if="bilan.acceptes.length">{{ t('signalement.suivi') }}</li>
          </ul>
          <p v-if="suite.erreur" class="erreur" role="alert">{{ t('signalement.suite.echec', { message: suite.erreur }) }}</p>
        </template>

        <p v-if="erreur" class="erreur" role="alert">{{ erreur }}</p>
      </div>
      <div class="boutons">
        <button type="button" class="btn btn-secondaire" :disabled="occupe" @click="fermer">{{ t(etat === 'pret' && signalable ? 'actions.annuler' : 'actions.fermer') }}</button>
        <button v-if="(etat === 'pret' && apercu && !apercu.configure) || bilan?.code === 'signalspam_identifiants'" type="button" class="btn btn-principal" @click="emit('reglages')">{{ t('signalement.ouvrirReglages') }}</button>
        <button v-else-if="etat === 'pret' && signalable" type="button" class="btn btn-principal" @click="signaler">{{ t('signalement.confirmer') }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.voile { position: fixed; inset: 0; z-index: 50; display: flex; align-items: center; justify-content: center; padding: 24px; background: rgba(0, 0, 0, 0.32); }
/* Le titre et les boutons restent en place ; le contenu defile entre les deux. */
.fenetre { width: 100%; max-width: 560px; max-height: 100%; overflow: hidden; box-sizing: border-box; padding: 24px; display: flex; flex-direction: column; gap: 12px; border-radius: 16px; background: var(--carte); color: var(--txt); box-shadow: inset 0 0 0 1px var(--trait), 0 16px 48px rgba(0, 0, 0, 0.24); outline: 0; }
.contenu { flex: 1 1 auto; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 12px; }
h2 { margin: 0; font-size: 18px; font-weight: 500; }
p { margin: 0; }
.question { font-size: 15px; line-height: 22px; }
.aide { font-size: 13px; line-height: 19px; color: var(--sec); }
.notes { margin: 0; padding: 0 0 0 18px; display: flex; flex-direction: column; gap: 4px; font-size: 13px; line-height: 19px; color: var(--sec); }
.notes:empty { display: none; }
.erreur { font-size: 13px; line-height: 19px; color: var(--erreur); }
.boutons { flex: 0 0 auto; display: flex; justify-content: flex-end; gap: 8px; flex-wrap: wrap; margin-top: 4px; }
.messages { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
.messages li { flex: 0 0 auto; display: flex; flex-direction: column; gap: 2px; padding: 8px 0; border-bottom: 1px solid var(--trait); min-width: 0; }
.messages li:last-child { border-bottom: 0; }
.qui { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; min-width: 0; }
.nom { font-weight: 500; overflow-wrap: anywhere; }
.adresse { font-size: 13px; color: var(--sec); overflow-wrap: anywhere; }
.sec { margin-left: auto; font-size: 12px; color: var(--sec); white-space: nowrap; }
.mono { font-family: var(--mono); }
.objet { font-size: 13px; line-height: 19px; color: var(--sec); overflow-wrap: anywhere; }
.suites { flex: 0 0 auto; display: flex; flex-direction: column; gap: 6px; padding-top: 12px; border-top: 1px solid var(--trait); }
.choix { display: inline-flex; align-items: center; gap: 8px; font-size: 13px; cursor: pointer; }
.choix input { flex: 0 0 auto; width: 16px; height: 16px; margin: 0; }
.retrait { margin-left: 24px; }
</style>
