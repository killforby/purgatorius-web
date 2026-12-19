<script setup>
// Fenetre « Vider les indesirables » (ou, avec role = 'corbeille', « Vider la
// corbeille ») d'une boite a dossiers : suppression definitive de tout ce que
// la derniere synchro a vu dans le dossier.
// Avant de confirmer, elle montre le nombre de messages, leur taille et les
// expediteurs les plus presents (pour reperer un message classe a tort), et
// avertit qu'il n'y a aucun retour en arriere. Le nombre affiche est transmis
// avec la demande : si le dossier a change entre-temps, rien n'est supprime
// et le contenu a jour est reaffiche.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import { ApercuVidageCorbeilleOutlook, ApercuVidageIndesirablesOutlook, ViderCorbeilleOutlook, ViderIndesirablesOutlook } from '../../wailsjs/go/app/App';
import { t } from '../i18n.js';
import { tf } from '../fournisseurs.js';
import { fmtNombre, fmtTaille } from '../format.js';
import { texteErreurAction as texteErreur } from '../erreurs.js';

const props = defineProps({
  compteId: { type: String, required: true },
  role: { type: String, default: 'indesirables' }, // 'indesirables' | 'corbeille'
});
const deLaCorbeille = computed(() => props.role === 'corbeille');
// Textes propres a la corbeille ; les autres sont communs aux deux dossiers.
const PROPRES = ['titre', 'lecture', 'question1', 'question', 'avertissement1', 'avertissement', 'vide'];
function cle(nom) { return (deLaCorbeille.value && PROPRES.includes(nom) ? 'vidageCorb.' : 'vidageInd.') + nom; }
// Action annoncee par l'application avec l'avancement de ce vidage.
const actionSuivie = computed(() => (deLaCorbeille.value ? 'vidage' : 'vidage_indesirables'));
// change(n) : la boite a change (n messages supprimes ou deja partis), la
// carte est a recharger.
const emit = defineEmits(['fermer', 'change']);

const boite = ref(null);
const etat = ref('chargement'); // chargement | pret | encours | fait | erreur
const erreur = ref('');
const change = ref(false); // le dossier a change entre l'affichage et la confirmation
const apercu = ref(null); // { nombre, taille, expediteurs, autres }
const avancement = ref(null); // { etape, faits, total }
const bilan = ref(null); // resultat du vidage
const occupe = computed(() => etat.value === 'chargement' || etat.value === 'encours');

async function charger() {
  try {
    const ap = await (deLaCorbeille.value ? ApercuVidageCorbeilleOutlook : ApercuVidageIndesirablesOutlook)(props.compteId);
    apercu.value = { ...ap, expediteurs: ap.expediteurs || [] };
    etat.value = 'pret';
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

async function vider() {
  if (etat.value !== 'pret' || !apercu.value?.nombre) return;
  etat.value = 'encours';
  avancement.value = null;
  change.value = false;
  erreur.value = '';
  try {
    const r = await (deLaCorbeille.value ? ViderCorbeilleOutlook : ViderIndesirablesOutlook)(props.compteId, apercu.value.nombre);
    if (r.code === 'ecart') {
      // Rien n'a ete supprime : le contenu a jour est montre, a confirmer
      // de nouveau.
      etat.value = 'chargement';
      await charger();
      change.value = etat.value === 'pret';
      return;
    }
    bilan.value = r;
    if (r.code) erreur.value = texteErreur(r.code, r.detail);
    etat.value = 'fait';
    emit('change', r.deplaces + r.absents);
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}
const texteAvancement = computed(() => {
  const a = avancement.value;
  if (!a || !a.total) return t('actions.verification');
  return tf(a.etape === 'suppression' ? 'bilanMs.suppression' : 'bilanMs.verification', { faits: fmtNombre(a.faits), total: fmtNombre(a.total) });
});

function fermer() { if (!occupe.value) emit('fermer'); }
// Tant que la fenetre est ouverte, elle a le clavier (ecoute au niveau du
// document). Echap ferme ; Tab reste dans la fenetre.
function touche(ev) {
  if (ev.key === 'Escape') { ev.stopPropagation(); ev.preventDefault(); fermer(); return; }
  if (ev.key !== 'Tab' || !boite.value) return;
  const cibles = [...boite.value.querySelectorAll('button:not([disabled])')];
  const actif = document.activeElement;
  const dedans = boite.value.contains(actif);
  if (!cibles.length) { ev.preventDefault(); boite.value.focus(); return; }
  const premier = cibles[0];
  const dernier = cibles[cibles.length - 1];
  if (ev.shiftKey && (!dedans || actif === premier || actif === boite.value)) { ev.preventDefault(); dernier.focus(); }
  else if (!ev.shiftKey && (!dedans || actif === dernier)) { ev.preventDefault(); premier.focus(); }
}
// Le bouton qui avait le focus a disparu : le focus revient sur la fenetre.
// Jamais de lui-meme sur le bouton qui supprime.
watch(etat, async () => {
  await nextTick();
  if (boite.value && !boite.value.contains(document.activeElement)) boite.value.focus();
});

let desabonner = null;
onMounted(async () => {
  desabonner = EventsOn('corbeille:progression', (ev) => {
    if (ev && ev.compte === props.compteId && ev.action === actionSuivie.value && etat.value === 'encours') avancement.value = ev;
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
    <div ref="boite" class="fenetre" role="dialog" aria-modal="true" aria-labelledby="titre-vidage" tabindex="-1" :aria-busy="occupe">
      <h2 id="titre-vidage">{{ tf(cle('titre')) }}</h2>
      <div class="contenu">
        <p v-if="etat === 'chargement'" class="aide" role="status">{{ tf(cle('lecture')) }}</p>
        <template v-else-if="apercu && etat === 'pret'">
          <p v-if="change" class="erreur" role="alert">{{ t('vidageInd.change') }}</p>
          <template v-if="apercu.nombre">
            <p class="question">{{ tf(cle(apercu.nombre > 1 ? 'question' : 'question1'), { n: fmtNombre(apercu.nombre), taille: fmtTaille(apercu.taille) }) }}</p>
            <p class="avertissement" role="note">
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3l9.5 16.5h-19z" /><path d="M12 10v4.5" /><path d="M12 17.2v.3" /></svg>
              <span><strong>{{ t('vidageInd.avertissementTitre') }}</strong> {{ t(cle(apercu.nombre > 1 ? 'avertissement' : 'avertissement1')) }}</span>
            </p>
            <section v-if="apercu.expediteurs.length" class="qui-dedans" :aria-label="t('vidageInd.expediteurs')">
              <h3>{{ t('vidageInd.expediteurs') }}</h3>
              <ul class="expediteurs">
                <li v-for="e in apercu.expediteurs" :key="e.adresse">
                  <span class="qui">
                    <span class="nom">{{ e.nom || e.adresse || t('vidageInd.inconnu') }}</span>
                    <span v-if="e.nom && e.adresse" class="adresse">{{ e.adresse }}</span>
                    <span v-if="e.bloque && !deLaCorbeille" class="etiquette">{{ t('vidageInd.bloque') }}</span>
                  </span>
                  <span class="sec mono">{{ t(e.messages > 1 ? 'vidageInd.messages' : 'vidageInd.messages1', { n: fmtNombre(e.messages), taille: fmtTaille(e.taille) }) }}</span>
                </li>
              </ul>
              <p v-if="apercu.autres" class="aide">{{ t(apercu.autres > 1 ? 'vidageInd.autres' : 'vidageInd.autres1', { n: fmtNombre(apercu.autres) }) }}</p>
            </section>
            <ul class="notes">
              <li>{{ t('vidageInd.noteSynchro') }}</li>
            </ul>
          </template>
          <p v-else class="question">{{ tf(cle('vide')) }}</p>
        </template>
        <p v-else-if="etat === 'encours'" class="aide" role="status">{{ texteAvancement }}</p>
        <template v-else-if="etat === 'fait' && bilan">
          <p class="question" role="status">{{ t(bilan.deplaces > 1 ? 'vidageInd.fait' : bilan.deplaces ? 'vidageInd.fait1' : 'vidageInd.fait0', { n: fmtNombre(bilan.deplaces), taille: fmtTaille(bilan.taille) }) }}</p>
          <ul class="notes">
            <li v-if="bilan.absents">{{ t('actions.indesirables.absents', { n: fmtNombre(bilan.absents) }) }}</li>
            <li v-if="bilan.ambigus">{{ t('corbeille.ambigusMs', { n: fmtNombre(bilan.ambigus) }) }}</li>
            <li v-if="bilan.refuses">{{ tf('corbeille.refusesMs', { n: fmtNombre(bilan.refuses) }) }}</li>
          </ul>
        </template>
        <p v-if="erreur" class="erreur" role="alert">{{ erreur }}</p>
      </div>
      <div class="boutons">
        <button type="button" class="btn btn-secondaire" :disabled="occupe" @click="fermer">{{ t(etat === 'pret' && apercu?.nombre ? 'actions.annuler' : 'actions.fermer') }}</button>
        <button v-if="etat === 'pret' && apercu?.nombre" type="button" class="btn danger" @click="vider">{{ t(apercu.nombre > 1 ? 'vidageInd.confirmer' : 'vidageInd.confirmer1', { n: fmtNombre(apercu.nombre) }) }}</button>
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
h3 { margin: 0 0 2px; font-size: 13px; font-weight: 500; color: var(--sec); }
p { margin: 0; }
.question { font-size: 15px; line-height: 22px; }
.avertissement { flex: 0 0 auto; display: flex; align-items: flex-start; gap: 10px; padding: 10px 12px; border-radius: 8px; box-shadow: inset 0 0 0 1px var(--erreur); color: var(--erreur); font-size: 14px; line-height: 20px; }
.avertissement svg { flex: 0 0 auto; margin-top: 1px; }
.avertissement strong { font-weight: 600; }
.qui-dedans { flex: 0 0 auto; display: flex; flex-direction: column; gap: 2px; }
.expediteurs { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
.expediteurs li { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; padding: 6px 0; border-bottom: 1px solid var(--trait); min-width: 0; font-size: 13px; }
.expediteurs li:last-child { border-bottom: 0; }
.qui { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; min-width: 0; }
.nom { font-weight: 500; overflow-wrap: anywhere; }
.adresse { color: var(--sec); overflow-wrap: anywhere; }
.etiquette { flex: 0 0 auto; padding: 0 6px; border-radius: 6px; background: var(--releve); color: var(--sec); font-size: 12px; line-height: 18px; white-space: nowrap; }
.sec { flex: 0 0 auto; font-size: 12px; color: var(--sec); white-space: nowrap; }
.mono { font-family: var(--mono); }
.aide { font-size: 13px; line-height: 19px; color: var(--sec); }
.notes { margin: 0; padding: 0 0 0 18px; display: flex; flex-direction: column; gap: 4px; font-size: 13px; line-height: 19px; color: var(--sec); }
.notes:empty { display: none; }
.erreur { font-size: 13px; line-height: 19px; color: var(--erreur); }
.boutons { flex: 0 0 auto; display: flex; justify-content: flex-end; gap: 8px; flex-wrap: wrap; margin-top: 4px; }
.danger { background: var(--erreur); color: #fff; }
</style>
