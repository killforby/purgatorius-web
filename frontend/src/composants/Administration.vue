<script setup>
// Ecran « Administration » : l'historique des actions de l'application dans
// les boites (tous comptes), et les reglages.
//
// Historique : une ligne par action (date, compte, action, nombre et taille
// ou expediteur, issue, lancee par la personne ou par l'application), la plus
// recente d'abord, avec le total de ce qui a ete supprime pour de bon. Rien
// ne s'y modifie.
//
// Reglages : chaque changement s'applique et s'enregistre aussitot. Aucun ne
// permet de couper une confirmation ou une verification faite avant d'ecrire
// dans une boite.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { DefinirLangue, DefinirReglages, DefinirSynchroAuto, EnregistrerSignalSpam, EtatSignalSpam, Historique, OublierSignalSpam, TesterSignalSpam, Version } from '../../wailsjs/go/app/App';
import { choisirLangue, langue, t } from '../i18n.js';
import { fmtDate, fmtNombre, fmtTaille } from '../format.js';
import { texteErreurAction, texteErreurSignalSpam } from '../erreurs.js';
import { chargerReglages, reglages, versGo, DUREES_HISTORIQUE, NOMBRES_LETTRES, PERIODES, PLAFONDS } from '../reglages.js';
import { deconnecter, modeWeb, qui, serveur, texteRefus } from '../web.js';
import Utilisateurs from './Utilisateurs.vue';
import { DEPOT, DEPOT_ORIGINE } from '../depot.js';

const props = defineProps({
  synchroAuto: { type: Boolean, required: true }, // synchro automatique activee
  // Onglet ouvert a l'arrivee : 'historique', 'reglages', ou 'signalspam'
  // (les reglages, deroules jusqu'au compte Signal Spam).
  onglet: { type: String, default: 'historique' },
});
// change : un reglage garde hors d'ici (synchro automatique, langue) a
// change, l'etat de l'application est a relire.
const emit = defineEmits(['fermer', 'change']);

const boite = ref(null);
const vue = ref(props.onglet === 'historique' ? 'historique' : 'reglages'); // historique | reglages | utilisateurs (version web, administrateur)

// --- Mot de passe de la personne connectee (version web) ---
const saisieMdp = ref(false);
const mdpActuel = ref('');
const mdpNouveau = ref('');
const mdpConfirme = ref('');
const occupeMdp = ref(false);
const messageMdp = ref(null); // { texte, erreur }
// Version web, rubrique « A propos » : le numero de version du serveur.
const version = ref('');
if (modeWeb) Version().then((v) => { version.value = v || ''; }).catch(() => {});

function ouvrirMdp() { saisieMdp.value = true; messageMdp.value = null; }
function fermerMdp() {
  saisieMdp.value = false;
  mdpActuel.value = '';
  mdpNouveau.value = '';
  mdpConfirme.value = '';
}
async function changerMdp() {
  if (occupeMdp.value) return;
  occupeMdp.value = true;
  messageMdp.value = null;
  const rep = await serveur.changerMotDePasse(mdpActuel.value, mdpNouveau.value);
  occupeMdp.value = false;
  if (!rep.ok) { messageMdp.value = { texte: texteRefus(rep), erreur: true }; return; }
  fermerMdp();
  messageMdp.value = { texte: t('regl.mdp.change'), erreur: false };
}

// --- Historique ---
const etat = ref('chargement'); // chargement | pret | erreur
const erreur = ref('');
const histo = ref(null); // { lignes, total, supprimes, liberes, comptes, conservation, lignesMax }
const filtre = ref(''); // '' | corbeille | indesirables | desinscriptions | blocages
const compte = ref(''); // identifiant du compte, '' : tous

const FAMILLES = {
  corbeille: ['corbeille', 'vidage_corbeille'],
  indesirables: ['indesirables', 'vidage_indesirables'],
  desinscriptions: ['desinscription', 'lien'],
  blocages: ['bloque', 'debloque', 'blocage_deplace'],
  signalements: ['signalement'],
};

async function charger() {
  try {
    const h = await Historique();
    histo.value = { ...h, lignes: h.lignes || [], comptes: h.comptes || [] };
    if (compte.value && !histo.value.comptes.some((c) => c.id === compte.value)) compte.value = '';
    etat.value = 'pret';
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

const visibles = computed(() => (histo.value?.lignes || []).filter((l) => (!compte.value || l.compte === compte.value) && (!filtre.value || FAMILLES[filtre.value].includes(l.action))));

function detail(l) {
  if (l.qui && !l.nombre) return l.qui;
  const n = l.nombre || 0;
  let d = '';
  if (n || !l.qui) d = l.taille ? t(n > 1 ? 'histo.messages' : 'histo.messages1', { n: fmtNombre(n), taille: fmtTaille(l.taille) }) : t(n > 1 ? 'histo.nombre' : 'histo.nombre1', { n: fmtNombre(n) });
  if (l.qui) d += ' · ' + l.qui;
  return d;
}
const CODES = ['refus', 'redirection', 'reseau', 'adresse'];
const CODES_SIGNALEMENT = ['signalspam_identifiants', 'signalspam_reseau', 'signalspam_reponse'];
function raison(l) {
  const parts = [];
  if (l.laisses) parts.push(t(l.laisses > 1 ? 'histo.laisses' : 'histo.laisses1', { n: fmtNombre(l.laisses) }));
  if (l.code && l.action === 'signalement') parts.push(CODES_SIGNALEMENT.includes(l.code) ? t('histo.code.' + l.code) : texteErreurAction(l.code, ''));
  else if (l.code) parts.push((l.action === 'desinscription' || l.action === 'lien') && CODES.includes(l.code) ? t('histo.code.' + l.code) : texteErreurAction(l.code, ''));
  return parts.join(' · ');
}
function duree(jours) { return t('regl.duree.' + (jours > 0 ? jours : 'toujours')); }

// --- Reglages ---
const occupe = ref(false);
const echec = ref('');

async function regler(champ, valeur) {
  if (occupe.value || reglages[champ] === valeur) return;
  occupe.value = true;
  echec.value = '';
  try {
    chargerReglages(await DefinirReglages(versGo({ ...reglages, [champ]: valeur })));
    // La conservation a pu elaguer l'historique.
    if (champ === 'historiqueJours') await charger();
    emit('change');
  } catch (e) {
    echec.value = t('regl.echec', { message: String(e) });
  } finally {
    occupe.value = false;
  }
}
async function reglerSynchro(active) {
  if (occupe.value) return;
  occupe.value = true;
  echec.value = '';
  try {
    await DefinirSynchroAuto(active);
    emit('change');
  } catch (e) {
    echec.value = t('regl.echec', { message: String(e) });
  } finally {
    occupe.value = false;
  }
}
async function reglerLangue(l) {
  if (langue.value === l) return;
  choisirLangue(l);
  try { await DefinirLangue(l); emit('change'); } catch (_) { /* memorisation facultative */ }
}

// --- Compte Signal Spam ---
// Les identifiants du compte Signal Spam de la personne, pour signaler des
// messages. Ils sont presentes au service avant d'etre enregistres ; le mot
// de passe ne revient jamais ici une fois enregistre.
const signalSpam = ref({ configure: false, identifiant: '' });
const saisieSS = ref(false); // le formulaire est ouvert
const identifiantSS = ref('');
const motDePasseSS = ref('');
const occupeSS = ref(false);
const messageSS = ref(null); // { texte, erreur }

async function chargerSignalSpam() {
  try {
    signalSpam.value = await EtatSignalSpam();
    saisieSS.value = !signalSpam.value.configure;
    identifiantSS.value = signalSpam.value.identifiant || '';
  } catch (_) { /* le formulaire reste propose */ saisieSS.value = true; }
}
function raisonSS(r) { return r.code === 'signalspam_reseau' ? t('regl.signalspam.injoignable') : t('regl.signalspam.reponse', { detail: r.detail || '' }); }
async function enregistrerSS() {
  if (occupeSS.value || !identifiantSS.value.trim() || !motDePasseSS.value) return;
  occupeSS.value = true;
  messageSS.value = null;
  try {
    const r = await EnregistrerSignalSpam(identifiantSS.value, motDePasseSS.value);
    if (r.ok) {
      motDePasseSS.value = '';
      await chargerSignalSpam();
      messageSS.value = r.verifie ? { texte: t('regl.signalspam.verifie') } : { texte: t('regl.signalspam.nonVerifie', { raison: raisonSS(r) }) };
    } else {
      messageSS.value = { erreur: true, texte: r.code === 'signalspam_identifiants' ? t('regl.signalspam.refuse') : texteErreurSignalSpam(r.code, r.detail) };
    }
  } catch (e) {
    messageSS.value = { erreur: true, texte: String(e) };
  } finally {
    occupeSS.value = false;
  }
}
async function testerSS() {
  if (occupeSS.value) return;
  occupeSS.value = true;
  messageSS.value = null;
  try {
    const r = await TesterSignalSpam();
    messageSS.value = r.ok ? { texte: t('regl.signalspam.testOk') } : { erreur: true, texte: texteErreurSignalSpam(r.code, r.detail) };
  } catch (e) {
    messageSS.value = { erreur: true, texte: String(e) };
  } finally {
    occupeSS.value = false;
  }
}
async function oublierSS() {
  if (occupeSS.value) return;
  occupeSS.value = true;
  messageSS.value = null;
  try {
    await OublierSignalSpam();
    motDePasseSS.value = '';
    await chargerSignalSpam();
    identifiantSS.value = '';
    messageSS.value = { texte: t('regl.signalspam.oublie') };
  } catch (e) {
    messageSS.value = { erreur: true, texte: String(e) };
  } finally {
    occupeSS.value = false;
  }
}
function changerSS() { messageSS.value = null; motDePasseSS.value = ''; saisieSS.value = true; }
function annulerSS() { messageSS.value = null; motDePasseSS.value = ''; identifiantSS.value = signalSpam.value.identifiant || ''; saisieSS.value = false; }

function fermer() { emit('fermer'); }
// Tant que l'ecran est ouvert, il a le clavier (ecoute au niveau du
// document). Echap ferme ; Tab reste dans la fenetre.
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
watch(vue, async () => {
  await nextTick();
  if (boite.value && !boite.value.contains(document.activeElement)) boite.value.focus();
});

onMounted(async () => {
  document.addEventListener('keydown', touche, true);
  charger();
  const pret = chargerSignalSpam();
  await nextTick();
  boite.value?.focus();
  if (props.onglet === 'signalspam') {
    // Arrivee depuis la fenetre de signalement : droit au compte Signal Spam.
    await pret;
    await nextTick();
    const section = boite.value?.querySelector('.signalspam');
    section?.scrollIntoView({ block: 'start' });
    section?.querySelector('input')?.focus();
  }
});
onBeforeUnmount(() => document.removeEventListener('keydown', touche, true));
</script>

<template>
  <div class="voile" @pointerdown.self="fermer">
    <div ref="boite" class="fenetre" role="dialog" aria-modal="true" aria-labelledby="titre-admin" tabindex="-1">
      <div class="tete">
        <h2 id="titre-admin">{{ t('admin.titre') }}</h2>
        <div class="onglets" role="tablist">
          <button type="button" role="tab" :aria-selected="vue === 'historique'" @click="vue = 'historique'">{{ t('admin.onglet.historique') }}</button>
          <button type="button" role="tab" :aria-selected="vue === 'reglages'" @click="vue = 'reglages'">{{ t('admin.onglet.reglages') }}</button>
          <button v-if="modeWeb && qui.admin" type="button" role="tab" :aria-selected="vue === 'utilisateurs'" @click="vue = 'utilisateurs'">{{ t('admin.onglet.utilisateurs') }}</button>
        </div>
      </div>

      <!-- Historique -->
      <template v-if="vue === 'historique'">
        <p v-if="etat === 'chargement'" class="aide" role="status">{{ t('histo.chargement') }}</p>
        <p v-else-if="etat === 'erreur'" class="erreur" role="alert">{{ erreur }}</p>
        <template v-else-if="histo">
          <div class="bilan">
            <p v-if="histo.supprimes" class="chiffre"><strong>{{ fmtTaille(histo.liberes) }}</strong> {{ t(histo.supprimes > 1 ? 'histo.liberes' : 'histo.liberes1', { n: fmtNombre(histo.supprimes) }) }}</p>
            <p v-else class="chiffre">{{ t('histo.rienSupprime') }}</p>
            <p class="aide">{{ t(histo.total > 1 ? 'histo.total' : histo.total ? 'histo.total1' : 'histo.total0', { n: fmtNombre(histo.total) }) }} · {{ t('histo.conservation', { duree: duree(histo.conservation), max: fmtNombre(histo.lignesMax) }) }}</p>
          </div>
          <div v-if="histo.total" class="filtres">
            <div class="segments" role="radiogroup" :aria-label="t('histo.filtre')">
              <button type="button" role="radio" :aria-checked="filtre === ''" @click="filtre = ''">{{ t('histo.filtre.tout') }}</button>
              <button v-for="f in Object.keys(FAMILLES)" :key="f" type="button" role="radio" :aria-checked="filtre === f" @click="filtre = f">{{ t('histo.filtre.' + f) }}</button>
            </div>
            <div v-if="histo.comptes.length > 1" class="segments" role="radiogroup" :aria-label="t('histo.comptes')">
              <button type="button" role="radio" :aria-checked="compte === ''" @click="compte = ''">{{ t('histo.tousComptes') }}</button>
              <button v-for="c in histo.comptes" :key="c.id" type="button" role="radio" :aria-checked="compte === c.id" @click="compte = c.id">{{ c.nom || c.id }}</button>
            </div>
          </div>
          <div class="contenu">
            <p v-if="!histo.total" class="question">{{ t('histo.vide') }}</p>
            <p v-else-if="!visibles.length" class="aide">{{ t('histo.rienPourCeFiltre') }}</p>
            <ol v-else class="actions">
              <li v-for="(l, i) in visibles" :key="i" :class="l.issue">
                <div class="ligne1">
                  <span class="quoi">{{ t('histo.action.' + l.action) }}</span>
                  <span class="issue">{{ t('histo.issue.' + l.issue) }}</span>
                </div>
                <div class="ligne2">
                  <span class="detail">{{ detail(l) }}</span>
                  <span v-if="raison(l)" class="raison">{{ raison(l) }}</span>
                </div>
                <div class="ligne3 mono">
                  <span>{{ fmtDate(l.date * 1000) }}</span>
                  <span v-if="histo.comptes.length > 1"> · {{ l.nom || l.compte }}</span>
                  <span v-if="l.mode"> · {{ t('histo.mode.' + l.mode) }}</span>
                </div>
              </li>
            </ol>
            <p v-if="histo.total > histo.lignes.length" class="aide">{{ t('histo.affichees', { n: fmtNombre(histo.lignes.length) }) }}</p>
          </div>
        </template>
      </template>

      <!-- Reglages -->
      <template v-else-if="vue === 'reglages'">
        <div class="contenu">
          <p v-if="echec" class="erreur" role="alert">{{ echec }}</p>

          <section class="groupe" aria-labelledby="regl-synchro">
            <h3 id="regl-synchro">{{ t('regl.synchro') }}</h3>
            <label class="choix"><input type="checkbox" :checked="synchroAuto" :disabled="occupe" @change="reglerSynchro($event.target.checked)"> {{ t('regl.synchro.active') }}</label>
            <div class="rang">
              <span class="nom">{{ t('regl.synchro.frequence') }}</span>
              <div class="segments" role="radiogroup" :aria-label="t('regl.synchro.frequence')">
                <button v-for="p in PERIODES" :key="p" type="button" role="radio" :aria-checked="reglages.periodeSynchro === p" :disabled="occupe" @click="regler('periodeSynchro', p)">{{ t('regl.periode.' + p) }}</button>
              </div>
            </div>
            <p class="aide">{{ t('regl.synchro.aide') }}</p>
          </section>

          <section class="groupe" aria-labelledby="regl-blocage">
            <h3 id="regl-blocage">{{ t('regl.blocage') }}</h3>
            <div class="rang">
              <span class="nom">{{ t('regl.blocage.seuil') }}</span>
              <div class="segments" role="radiogroup" :aria-label="t('regl.blocage.seuil')">
                <button v-for="p in PLAFONDS" :key="p" type="button" role="radio" :aria-checked="reglages.plafondBlocage === p" :disabled="occupe" @click="regler('plafondBlocage', p)">{{ t('regl.messages', { n: fmtNombre(p) }) }}</button>
              </div>
            </div>
            <p class="aide">{{ t('regl.blocage.aide') }}</p>
          </section>

          <section class="groupe" aria-labelledby="regl-lettres">
            <h3 id="regl-lettres">{{ t('regl.lettres') }}</h3>
            <div class="rang">
              <span class="nom">{{ t('regl.lettres.nombre') }}</span>
              <div class="segments" role="radiogroup" :aria-label="t('regl.lettres.nombre')">
                <button v-for="n in NOMBRES_LETTRES" :key="n" type="button" role="radio" :aria-checked="reglages.lettresMax === n" :disabled="occupe" @click="regler('lettresMax', n)">{{ fmtNombre(n) }}</button>
              </div>
            </div>
            <p class="aide">{{ t('regl.lettres.aide') }}</p>
          </section>

          <section class="groupe" aria-labelledby="regl-historique">
            <h3 id="regl-historique">{{ t('regl.historique') }}</h3>
            <div class="rang">
              <span class="nom">{{ t('regl.historique.duree') }}</span>
              <div class="segments" role="radiogroup" :aria-label="t('regl.historique.duree')">
                <button v-for="d in DUREES_HISTORIQUE" :key="d" type="button" role="radio" :aria-checked="reglages.historiqueJours === d" :disabled="occupe" @click="regler('historiqueJours', d)">{{ duree(d) }}</button>
              </div>
            </div>
            <p class="aide">{{ t('regl.historique.aide') }}</p>
          </section>

          <section class="groupe signalspam" aria-labelledby="regl-signalspam">
            <h3 id="regl-signalspam">{{ t('regl.signalspam') }}</h3>
            <p class="aide">{{ t('regl.signalspam.aide') }}</p>
            <div v-if="signalSpam.configure && !saisieSS" class="rang">
              <span class="nom">{{ t('regl.signalspam.compte') }} <strong class="compte-ss">{{ signalSpam.identifiant }}</strong></span>
              <span class="actions-ss">
                <button type="button" class="btn btn-secondaire petit" :disabled="occupeSS" @click="testerSS">{{ t('regl.signalspam.tester') }}</button>
                <button type="button" class="btn btn-secondaire petit" :disabled="occupeSS" @click="changerSS">{{ t('regl.signalspam.changer') }}</button>
                <button type="button" class="btn btn-secondaire petit" :disabled="occupeSS" @click="oublierSS">{{ t('regl.signalspam.oublier') }}</button>
              </span>
            </div>
            <form v-else class="saisie-ss" @submit.prevent="enregistrerSS">
              <p v-if="signalSpam.identifiant && !signalSpam.configure" class="aide">{{ t('regl.signalspam.incomplet') }}</p>
              <label class="saisie"><span>{{ t('regl.signalspam.identifiant') }}</span>
                <input v-model="identifiantSS" class="champ" type="text" name="identifiant-signalspam" autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore="true" data-form-type="other" autocapitalize="off" spellcheck="false" :disabled="occupeSS"></label>
              <label class="saisie"><span>{{ t('regl.signalspam.mdp') }}</span>
                <input v-model="motDePasseSS" class="champ" type="password" autocomplete="new-password" data-1p-ignore data-lpignore="true" data-bwignore="true" data-form-type="other" :disabled="occupeSS"></label>
              <p class="aide">{{ t('regl.signalspam.mdpAide') }}</p>
              <span class="actions-ss">
                <button type="submit" class="btn btn-principal petit" :disabled="occupeSS || !identifiantSS.trim() || !motDePasseSS">{{ t('regl.signalspam.enregistrer') }}</button>
                <button v-if="signalSpam.configure" type="button" class="btn btn-secondaire petit" :disabled="occupeSS" @click="annulerSS">{{ t('actions.annuler') }}</button>
              </span>
            </form>
            <p v-if="occupeSS" class="aide" role="status">{{ t('regl.signalspam.contact') }}</p>
            <p v-else-if="messageSS" :class="messageSS.erreur ? 'erreur' : 'aide etat-ss'" :role="messageSS.erreur ? 'alert' : 'status'">{{ messageSS.texte }}</p>
          </section>

          <section class="groupe" aria-labelledby="regl-apparence">
            <h3 id="regl-apparence">{{ t('regl.apparence') }}</h3>
            <div class="rang">
              <span class="nom">{{ t('regl.theme') }}</span>
              <div class="segments" role="radiogroup" :aria-label="t('regl.theme')">
                <button type="button" role="radio" :aria-checked="reglages.theme === ''" :disabled="occupe" @click="regler('theme', '')">{{ t('regl.theme.auto') }}</button>
                <button type="button" role="radio" :aria-checked="reglages.theme === 'clair'" :disabled="occupe" @click="regler('theme', 'clair')">{{ t('regl.theme.clair') }}</button>
                <button type="button" role="radio" :aria-checked="reglages.theme === 'sombre'" :disabled="occupe" @click="regler('theme', 'sombre')">{{ t('regl.theme.sombre') }}</button>
              </div>
            </div>
            <label class="choix"><input type="checkbox" :checked="reglages.daltonien" :disabled="occupe" @change="regler('daltonien', $event.target.checked)"> {{ t('regl.daltonien') }}</label>
            <p class="aide">{{ t('regl.daltonien.aide') }}</p>
            <div class="rang">
              <span class="nom">{{ t('regl.langue') }}</span>
              <div class="segments" role="radiogroup" :aria-label="t('regl.langue')">
                <button type="button" role="radio" :aria-checked="langue === 'fr'" @click="reglerLangue('fr')">Français</button>
                <button type="button" role="radio" :aria-checked="langue === 'en'" @click="reglerLangue('en')">English</button>
              </div>
            </div>
          </section>

          <!-- Version web seulement : la session de cet appareil, et le mot
               de passe de la personne connectee. -->
          <section v-if="modeWeb" class="groupe" aria-labelledby="regl-session">
            <h3 id="regl-session">{{ t('regl.session') }}</h3>
            <div class="rang">
              <span class="nom">{{ t('regl.session.qui') }} <strong class="compte-ss">{{ qui.identifiant }}</strong></span>
              <button type="button" class="btn btn-secondaire petit" @click="deconnecter">{{ t('regl.session.deconnecter') }}</button>
            </div>
            <p class="aide">{{ t('regl.session.aide') }}</p>
            <p v-if="qui.admin" class="aide">{{ t('regl.mdp.admin') }}</p>
            <template v-else>
              <button v-if="!saisieMdp" type="button" class="btn btn-secondaire petit gauche" @click="ouvrirMdp">{{ t('regl.mdp.changer') }}</button>
              <form v-else class="saisie-ss" @submit.prevent="changerMdp">
                <label class="saisie"><span>{{ t('regl.mdp.actuel') }}</span>
                  <input v-model="mdpActuel" class="champ" type="password" autocomplete="current-password" :disabled="occupeMdp"></label>
                <label class="saisie"><span>{{ t('regl.mdp.nouveau') }}</span>
                  <input v-model="mdpNouveau" class="champ" type="password" autocomplete="new-password" :disabled="occupeMdp"></label>
                <label class="saisie"><span>{{ t('regl.mdp.confirmer') }}</span>
                  <input v-model="mdpConfirme" class="champ" type="password" autocomplete="new-password" :disabled="occupeMdp"></label>
                <p class="aide">{{ t('regl.mdp.aide') }}</p>
                <span class="actions-ss">
                  <button type="submit" class="btn btn-principal petit" :disabled="occupeMdp || !mdpActuel || mdpNouveau.length < 8 || mdpNouveau !== mdpConfirme">{{ t('regl.mdp.valider') }}</button>
                  <button type="button" class="btn btn-secondaire petit" :disabled="occupeMdp" @click="fermerMdp">{{ t('actions.annuler') }}</button>
                </span>
              </form>
              <p v-if="messageMdp" :class="messageMdp.erreur ? 'erreur' : 'aide etat-ss'" :role="messageMdp.erreur ? 'alert' : 'status'">{{ messageMdp.texte }}</p>
            </template>
          </section>

          <!-- Version web seulement : d'ou vient cette version, et ou en lire
               le code source (demande de la licence AGPL). -->
          <section v-if="modeWeb" class="groupe" aria-labelledby="regl-apropos">
            <h3 id="regl-apropos">{{ t('apropos.titre') }}</h3>
            <p class="aide">{{ t('apropos.version', { version: version || 'dev' }) }}</p>
            <p class="aide">{{ t('apropos.fork') }} <a :href="DEPOT_ORIGINE" target="_blank" rel="noopener noreferrer">louis49/purgatorius</a></p>
            <p class="aide"><a :href="DEPOT" target="_blank" rel="noopener noreferrer">{{ t('apropos.source') }}</a></p>
          </section>
        </div>
      </template>

      <!-- ====================== Utilisateurs ====================== -->
      <Utilisateurs v-else-if="vue === 'utilisateurs'" />

      <div class="boutons">
        <button type="button" class="btn btn-secondaire" @click="fermer">{{ t('actions.fermer') }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.voile { position: fixed; inset: 0; z-index: 50; display: flex; align-items: center; justify-content: center; padding: 24px; background: rgba(0, 0, 0, 0.32); }
/* La tete et le bouton restent en place ; le contenu defile entre les deux. */
.fenetre { width: 100%; max-width: 820px; height: 100%; max-height: 860px; overflow: hidden; box-sizing: border-box; padding: 24px; display: flex; flex-direction: column; gap: 12px; border-radius: 16px; background: var(--carte); color: var(--txt); box-shadow: inset 0 0 0 1px var(--trait), 0 16px 48px rgba(0, 0, 0, 0.24); outline: 0; }
.tete { flex: 0 0 auto; display: flex; align-items: center; justify-content: space-between; gap: 16px; flex-wrap: wrap; }
h2 { margin: 0; font-size: 18px; font-weight: 500; }
h3 { margin: 0; font-size: 14px; font-weight: 500; }
p { margin: 0; }
.onglets { display: inline-flex; padding: 3px; gap: 2px; border-radius: 10px; background: var(--releve); }
.onglets button { min-height: 30px; padding: 0 14px; border: 0; border-radius: 8px; background: transparent; color: var(--sec); font-size: 13px; cursor: pointer; }
.onglets button[aria-selected="true"] { background: var(--carte); color: var(--txt); box-shadow: 0 0 0 1px var(--trait); }
.aide { font-size: 13px; line-height: 19px; color: var(--sec); }
.question { font-size: 15px; line-height: 22px; }
.erreur { flex: 0 0 auto; font-size: 13px; line-height: 19px; color: var(--erreur); }
.contenu { flex: 1 1 auto; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 12px; padding-right: 4px; }
.boutons { flex: 0 0 auto; display: flex; justify-content: flex-end; gap: 8px; margin-top: 4px; }
.mono { font-family: var(--mono); }

.bilan { flex: 0 0 auto; display: flex; flex-direction: column; gap: 2px; padding: 12px 14px; border-radius: 10px; background: var(--releve); }
.chiffre { font-size: 15px; line-height: 22px; }
.chiffre strong { font-weight: 600; }
.filtres { flex: 0 0 auto; display: flex; flex-direction: column; gap: 6px; }
.segments { display: inline-flex; flex-wrap: wrap; align-self: flex-start; padding: 3px; gap: 2px; border-radius: 10px; background: var(--releve); }
.segments button { min-height: 28px; padding: 0 12px; border: 0; border-radius: 8px; background: transparent; color: var(--sec); font-size: 13px; cursor: pointer; }
.segments button[aria-checked="true"] { background: var(--carte); color: var(--txt); box-shadow: 0 0 0 1px var(--trait); }
.segments button:disabled { cursor: default; }
.actions { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
.actions li { flex: 0 0 auto; display: flex; flex-direction: column; gap: 2px; padding: 10px 0; border-bottom: 1px solid var(--trait); min-width: 0; }
.actions li:last-child { border-bottom: 0; }
.ligne1 { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; }
.quoi { font-weight: 500; }
.issue { flex: 0 0 auto; font-size: 12px; color: var(--ok, var(--txt)); }
.partiel .issue, .echec .issue { color: var(--erreur); }
.ligne2 { display: flex; align-items: baseline; gap: 12px; flex-wrap: wrap; font-size: 13px; line-height: 19px; }
.detail { overflow-wrap: anywhere; }
.raison { color: var(--erreur); }
.ligne3 { font-size: 12px; color: var(--sec); }

.groupe { flex: 0 0 auto; display: flex; flex-direction: column; gap: 8px; padding: 14px 0; border-bottom: 1px solid var(--trait); }
.groupe:first-of-type { padding-top: 0; }
.groupe:last-child { border-bottom: 0; }
.rang { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.rang .nom { font-size: 13px; color: var(--sec); }
.rang .segments { align-self: auto; }
.choix { display: inline-flex; align-items: center; gap: 8px; font-size: 13px; cursor: pointer; }
.choix input { width: 16px; height: 16px; margin: 0; }
.compte-ss { font-weight: 500; color: var(--txt); overflow-wrap: anywhere; }
.actions-ss { display: inline-flex; gap: 8px; flex-wrap: wrap; }
.petit { min-height: 32px; padding: 0 12px; font-size: 13px; }
.saisie-ss { display: flex; flex-direction: column; gap: 8px; max-width: 420px; }
.saisie { display: flex; flex-direction: column; gap: 4px; font-size: 13px; color: var(--sec); }
.etat-ss { color: var(--txt); }
.gauche { align-self: flex-start; }
</style>
