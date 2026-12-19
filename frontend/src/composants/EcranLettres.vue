<script setup>
// Ecran « Newsletters » d'une boite Outlook, en deux onglets.
//
// Expediteurs : les plus gros expediteurs du compte et ce que chacun propose
// pour s'en desabonner (analyse en lecture seule, gardee d'une fois sur
// l'autre). On y coche ceux qui proposent la desinscription « en un clic »
// pour l'envoyer en lot, on fait visiter un lien, on envoie leurs mails au
// Purgatoire, on bloque. Au moment d'agir, l'application relit le message de
// l'expediteur : cet ecran ne recoit jamais l'adresse d'une demande.
//
// Bloques : les expediteurs bloques (leurs nouveaux messages partent au
// courrier indesirable apres chaque synchro), ce qui attend une confirmation,
// et le journal de ce qui a ete deplace.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import {
  AnalyserLettresOutlook, AppliquerBlocagesOutlook, BlocagesOutlook, BloquerExpediteursOutlook, DebloquerExpediteurOutlook, EnvoyerBlocPurgatoire,
  LettresOutlook, OuvrirLienLettreOutlook, SeDesinscrireLettresOutlook,
} from '../../wailsjs/go/app/App';
import { t } from '../i18n.js';
import { tf } from '../fournisseurs.js';
import { fmtDate, fmtJour, fmtNombre, fmtTaille } from '../format.js';
import { texteErreurAction as texteErreur } from '../erreurs.js';
import { texteBlocages as phraseBlocages } from '../blocages.js';

const props = defineProps({
  compteId: { type: String, required: true },
  onglet: { type: String, default: 'expediteurs' }, // onglet a l'ouverture : 'expediteurs' | 'bloques'
  // ecrit : l'application peut deplacer des messages dans cette boite, donc
  // bloquer des expediteurs. Sinon (boite Gmail) l'ecran ne montre que les
  // expediteurs : ni onglet « Bloques », ni bouton « Bloquer ».
  ecrit: { type: Boolean, default: true },
});
// change(n) : la boite ou le Purgatoire ont change, la carte est a recharger ;
// n : messages partis de leur dossier (la synchro les retrouve).
const emit = defineEmits(['fermer', 'change']);

const boite = ref(null);
const vue = ref(props.ecrit && props.onglet === 'bloques' ? 'bloques' : 'expediteurs');
const etat = ref('chargement'); // chargement | pret | analyse | envoi | erreur
const erreur = ref('');
const travail = ref(''); // expediteur dont une action est en cours (visite, Purgatoire, blocage)
const occupe = computed(() => etat.value === 'chargement' || etat.value === 'analyse' || etat.value === 'envoi' || !!travail.value);

// --- Expediteurs ---
const lignes = ref([]); // { adresse, nom, messages, taille, dernier, methode, cible, ouvrable, luLe, demandeLe, moyen, depuis, bloque, coche, issue, page, purgatoire }
const analyseLe = ref(0);
const lot = ref(20);
const toutes = ref(false); // montrer aussi ceux qui ne proposent rien
const avancement = ref(null); // { faits, total } pendant l'envoi des demandes
const parti = ref(null); // { nombre, taille } : dernier envoi au Purgatoire (ses lignes quittent la liste)

// Une ligne se montre si l'expediteur propose quelque chose, s'il est suivi
// ou bloque, ou tant que rien n'a ete lu.
const visibles = computed(() => lignes.value.filter((l) => toutes.value || !['aucune', 'illisible'].includes(l.methode) || l.demandeLe || l.bloque || l.issue || l.page));
const masquees = computed(() => lignes.value.length - visibles.value.length);
const cochables = computed(() => lignes.value.filter((l) => l.methode === 'clic' && !l.issue?.ok));
const cochees = computed(() => cochables.value.filter((l) => l.coche));
const toutCoche = computed({
  get: () => cochables.value.length > 0 && cochees.value.length === cochables.value.length,
  set: (v) => { for (const l of cochables.value) l.coche = v; },
});
const quittes = computed(() => lignes.value.filter((l) => l.issue?.ok && l.messages > 0 && !l.purgatoire));

async function chargerLettres() {
  const e = await LettresOutlook(props.compteId);
  const avant = new Map(lignes.value.map((l) => [l.adresse, l]));
  lignes.value = (e.lignes || []).map((l) => {
    const a = avant.get(l.adresse);
    return { ...l, coche: a?.coche || false, issue: a?.issue || null, page: a?.page || null, purgatoire: a?.purgatoire || null };
  });
  analyseLe.value = e.analyseLe || 0;
  lot.value = e.lot || 20;
}

async function analyser() {
  if (occupe.value && etat.value !== 'chargement') return;
  etat.value = 'analyse';
  erreur.value = '';
  try {
    const r = await AnalyserLettresOutlook(props.compteId);
    if (!r.ok) erreur.value = texteErreur(r.code, r.detail);
    await chargerLettres();
    etat.value = 'pret';
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

function texteMethode(l) {
  if (l.methode === 'clic') return t('lettres.methode.clic', { site: l.cible });
  if (l.methode === 'lien') return t(l.ouvrable ? 'lettres.methode.lien' : 'lettres.methode.lienSeul', { site: l.cible });
  if (l.methode === 'mail') return t('lettres.methode.mail', { adresse: l.cible });
  if (l.methode === 'aucune') return t('lettres.methode.aucune');
  if (l.methode === 'illisible') return t('lettres.methode.illisible');
  return t('lettres.methode.inconnue');
}
function texteSuivi(l) {
  if (!l.demandeLe) return '';
  return t(l.moyen === 'lien' ? 'lettres.suivi.lien' : 'lettres.suivi.clic', { date: fmtJour(l.demandeLe) });
}
function texteIssue(i) {
  if (i.ok) return t('actions.issue.ok');
  if (i.code === 'refus') return t('actions.issue.refus', { detail: i.detail || '' });
  if (i.code === 'change') return t('lettres.issue.change');
  return t('actions.issue.' + (['redirection', 'adresse', 'reseau', 'inconnu'].includes(i.code) ? i.code : 'reseau'));
}
function texteVisite(p) {
  if (p.code === 'refus') return t('actions.visite.refus', { detail: p.detail || '' });
  if (p.code === 'change') return t('lettres.issue.changeLien');
  return t('actions.visite.' + (['redirection', 'adresse', 'reseau', 'inconnu'].includes(p.code) ? p.code : 'reseau'));
}

// Demandes « en un clic » aux expediteurs coches, par lots : chaque lot relit
// les messages, puis envoie. La boite ne se lit pas : on s'arrete la.
async function seDesinscrire() {
  const voulus = cochees.value.map((l) => l.adresse);
  if (!voulus.length || occupe.value) return;
  etat.value = 'envoi';
  erreur.value = '';
  avancement.value = { faits: 0, total: voulus.length };
  try {
    for (let debut = 0; debut < voulus.length; debut += lot.value) {
      const res = await SeDesinscrireLettresOutlook(props.compteId, voulus.slice(debut, debut + lot.value));
      const lecture = (res || []).find((r) => r.code === 'lecture');
      if (lecture) {
        erreur.value = texteErreur(lecture.detail, '');
        break;
      }
      for (const r of res || []) {
        const l = lignes.value.find((x) => x.adresse === r.expediteur);
        if (l) { l.issue = r; l.coche = false; }
      }
      avancement.value = { faits: Math.min(debut + lot.value, voulus.length), total: voulus.length };
    }
    await chargerLettres();
    etat.value = 'pret';
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  } finally {
    avancement.value = null;
  }
}

async function ouvrirLien(l) {
  if (occupe.value) return;
  travail.value = l.adresse;
  erreur.value = '';
  try {
    const r = await OuvrirLienLettreOutlook(props.compteId, l.adresse);
    if (r.code === 'lecture') erreur.value = texteErreur(r.detail, '');
    else l.page = r;
    await chargerLettres();
  } catch (e) {
    erreur.value = String(e);
  } finally {
    travail.value = '';
  }
}

// Tous les mails d'un expediteur partent au Purgatoire (rien ne quitte la
// boite : la corbeille se decide dans la revue du Purgatoire).
async function versPurgatoire(cibles) {
  if (occupe.value) return;
  travail.value = cibles[0].adresse;
  erreur.value = '';
  const total = { nombre: 0, taille: 0 };
  try {
    for (const l of cibles) {
      const envoi = await EnvoyerBlocPurgatoire(props.compteId, { chemin: [{ axe: 'expediteur', valeur: l.adresse, exclure: [] }], boite: '', lecture: '', nombre: 0, taille: 0, recherche: '', texte: false });
      l.purgatoire = { nombre: envoi.nombre || 0, taille: envoi.taille || 0 };
      total.nombre += envoi.nombre || 0;
      total.taille += envoi.taille || 0;
    }
    parti.value = total;
    await chargerLettres();
    emit('change', 0);
  } catch (e) {
    erreur.value = String(e);
  } finally {
    travail.value = '';
  }
}

// --- Bloques ---
const bloques = ref([]); // { adresse, nom, depuis, deplaces }
const journal = ref([]); // { date, adresse, nombre }
const enAttente = ref(0);
const plafond = ref(100);
const annonce = ref(''); // ce que la derniere application des blocages a fait

async function chargerBlocages() {
  if (!props.ecrit) return;
  const e = await BlocagesOutlook(props.compteId);
  bloques.value = e.bloques || [];
  journal.value = e.journal || [];
  enAttente.value = e.enAttente || 0;
  plafond.value = e.plafond || 100;
}

async function bloquer(l) {
  if (occupe.value) return;
  travail.value = l.adresse;
  erreur.value = '';
  try {
    await BloquerExpediteursOutlook(props.compteId, [l.adresse]);
    await Promise.all([chargerLettres(), chargerBlocages()]);
  } catch (e) {
    erreur.value = String(e);
  } finally {
    travail.value = '';
  }
}
async function debloquer(adresse) {
  if (occupe.value) return;
  travail.value = adresse;
  erreur.value = '';
  try {
    await DebloquerExpediteurOutlook(props.compteId, adresse);
    await Promise.all([chargerLettres(), chargerBlocages()]);
  } catch (e) {
    erreur.value = String(e);
  } finally {
    travail.value = '';
  }
}

// L'attente d'une confirmation a son propre encart : pas d'annonce en plus.
function texteBlocages(r) { return r.enAttente && !r.code ? '' : phraseBlocages(r, texteErreur); }

// Confirmation quand trop de messages attendaient.
async function appliquer() {
  if (occupe.value) return;
  travail.value = '*';
  erreur.value = '';
  try {
    const r = await AppliquerBlocagesOutlook(props.compteId);
    annonce.value = texteBlocages(r);
    await chargerBlocages();
    emit('change', r.deplaces || 0);
  } catch (e) {
    erreur.value = String(e);
  } finally {
    travail.value = '';
  }
}

function nomDe(adresse) {
  if (!adresse) return t('blocages.plusieurs');
  return bloques.value.find((b) => b.adresse === adresse)?.nom || lignes.value.find((l) => l.adresse === adresse)?.nom || adresse;
}

// --- Fenetre ---
function fermer() { if (!occupe.value) emit('fermer'); }
// Tant que la fenetre est ouverte, elle a le clavier : Echap ferme, Tab reste
// dedans.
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
watch([etat, travail, vue], async () => {
  await nextTick();
  if (boite.value && !boite.value.contains(document.activeElement)) boite.value.focus();
});

let desabonner = null;
onMounted(async () => {
  document.addEventListener('keydown', touche, true);
  // Les blocages viennent d'etre appliques (apres une synchro) : l'onglet suit.
  desabonner = EventsOn('blocages:fin', (ev) => {
    if (!ev || ev.compte !== props.compteId) return;
    annonce.value = texteBlocages(ev);
    chargerBlocages().catch(() => {});
  });
  await nextTick();
  boite.value?.focus();
  try {
    await Promise.all([chargerLettres(), chargerBlocages()]);
    etat.value = 'pret';
    // Premiere ouverture : l'analyse se lance d'elle-meme (lecture seule).
    if (!analyseLe.value && lignes.value.length) await analyser();
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
});
onBeforeUnmount(() => {
  document.removeEventListener('keydown', touche, true);
  if (desabonner) desabonner();
});
</script>

<template>
  <div class="voile" @pointerdown.self="fermer">
    <div ref="boite" class="fenetre" role="dialog" aria-modal="true" aria-labelledby="titre-lettres" tabindex="-1" :aria-busy="occupe">
      <div class="tete">
        <h2 id="titre-lettres">{{ t('lettres.titre') }}</h2>
        <div v-if="ecrit" class="onglets" role="tablist">
          <button type="button" role="tab" :aria-selected="vue === 'expediteurs'" @click="vue = 'expediteurs'">{{ t('lettres.onglet.expediteurs') }}</button>
          <button type="button" role="tab" :aria-selected="vue === 'bloques'" @click="vue = 'bloques'">{{ t('lettres.onglet.bloques', { n: fmtNombre(bloques.length) }) }}</button>
        </div>
      </div>

      <!-- Expediteurs -->
      <template v-if="vue === 'expediteurs'">
        <div class="barre">
          <span v-if="etat === 'chargement'" class="aide" role="status">{{ t('lettres.chargement') }}</span>
          <span v-else-if="etat === 'analyse'" class="aide" role="status">{{ t('lettres.analyse') }}</span>
          <span v-else-if="analyseLe" class="aide">{{ t('lettres.analyseLe', { date: fmtDate(analyseLe * 1000) }) }}</span>
          <span v-else class="aide">{{ t('lettres.jamais') }}</span>
          <button type="button" class="btn btn-secondaire petit" :disabled="occupe || !lignes.length" @click="analyser">{{ t(analyseLe ? 'lettres.actualiser' : 'lettres.analyser') }}</button>
        </div>
        <div v-if="lignes.length" class="barre">
          <label class="choix"><input v-model="toutCoche" type="checkbox" :disabled="occupe || !cochables.length"> {{ t('lettres.toutCocher', { n: fmtNombre(cochables.length) }) }}</label>
          <label class="choix"><input v-model="toutes" type="checkbox"> {{ t('lettres.toutes') }}</label>
        </div>
        <div class="contenu">
          <p v-if="etat !== 'chargement' && !lignes.length" class="question">{{ t('lettres.vide') }}</p>
          <ul v-else class="expediteurs">
            <li v-for="l in visibles" :key="l.adresse">
              <div class="qui">
                <input v-if="l.methode === 'clic' && !l.issue?.ok" v-model="l.coche" type="checkbox" :disabled="occupe" :aria-label="t('actions.desinscription.cocher', { nom: l.nom || l.adresse })">
                <span v-else class="sans-case" aria-hidden="true" />
                <span class="nom">{{ l.nom || l.adresse }}</span>
                <span v-if="l.nom" class="adresse">{{ l.adresse }}</span>
                <span v-if="l.bloque" class="pastille">{{ t('lettres.bloque') }}</span>
                <span class="mono sec">{{ t(l.messages > 1 ? 'actions.nbMessages' : 'actions.nbMessages1', { n: fmtNombre(l.messages) }) }} · {{ fmtTaille(l.taille) }} · {{ fmtJour(l.dernier) }}</span>
              </div>
              <p class="moyen">{{ texteMethode(l) }}</p>
              <p v-if="l.demandeLe" class="moyen" :class="{ alerte: l.depuis > 0 }">
                {{ texteSuivi(l) }}<template v-if="l.depuis > 0"> · {{ t(l.depuis > 1 ? 'lettres.suivi.depuis' : 'lettres.suivi.depuis1', { n: fmtNombre(l.depuis) }) }}</template>
              </p>
              <p v-if="l.issue" class="issue" :class="{ ok: l.issue.ok }" role="status">{{ texteIssue(l.issue) }}</p>
              <div v-if="l.page" class="visite" role="status">
                <template v-if="l.page.ok && l.page.texte">
                  <p class="moyen">{{ t('actions.visite.reponse', { site: l.page.site }) }}</p>
                  <p class="reponse">{{ l.page.texte }}{{ l.page.tronque ? ' […]' : '' }}</p>
                  <p class="moyen">{{ t('actions.visite.aLire') }}</p>
                </template>
                <p v-else-if="l.page.ok" class="moyen">{{ t('actions.visite.sansTexte', { site: l.page.site }) }}</p>
                <p v-else class="issue">{{ texteVisite(l.page) }}</p>
              </div>
              <p v-if="l.purgatoire" class="issue ok" role="status">{{ t(l.purgatoire.nombre > 1 ? 'purgatoire.envoyes' : 'purgatoire.envoyes1', { n: fmtNombre(l.purgatoire.nombre), taille: fmtTaille(l.purgatoire.taille) }) }}</p>
              <p v-if="travail === l.adresse" class="moyen" role="status">{{ t('actions.desinscription.encours') }}</p>
              <p class="gestes">
                <button v-if="l.methode === 'lien' && l.ouvrable && !l.page?.ok" type="button" class="btn btn-secondaire petit" :disabled="occupe" @click="ouvrirLien(l)">{{ t('actions.visite.bouton') }}</button>
                <button v-if="l.messages > 0" type="button" class="btn btn-secondaire petit" :disabled="occupe" @click="versPurgatoire([l])">{{ t('lettres.purgatoire') }}</button>
                <template v-if="ecrit">
                  <button v-if="l.bloque" type="button" class="btn btn-secondaire petit" :disabled="occupe" @click="debloquer(l.adresse)">{{ t('lettres.debloquer') }}</button>
                  <button v-else type="button" class="btn btn-secondaire petit" :disabled="occupe" @click="bloquer(l)">{{ t('lettres.bloquer') }}</button>
                </template>
              </p>
            </li>
          </ul>
          <p v-if="masquees" class="aide">{{ t(masquees > 1 ? 'lettres.masquees' : 'lettres.masquees1', { n: fmtNombre(masquees) }) }}</p>
        </div>
        <p v-if="avancement" class="aide" role="status">{{ t('lettres.envoi', { faits: fmtNombre(avancement.faits), total: fmtNombre(avancement.total) }) }}</p>
        <p v-if="parti" class="fait" role="status">{{ t(parti.nombre > 1 ? 'purgatoire.envoyes' : 'purgatoire.envoyes1', { n: fmtNombre(parti.nombre), taille: fmtTaille(parti.taille) }) }}</p>
        <p v-if="cochees.length" class="aide">{{ tf('actions.desinscription.avertissement') }}</p>
        <div v-if="quittes.length" class="suite">
          <span>{{ t('actions.desinscription.suite') }}</span>
          <button type="button" class="btn btn-secondaire" :disabled="occupe" @click="versPurgatoire(quittes)">{{ t('actions.desinscription.purgatoire') }}</button>
        </div>
      </template>

      <!-- Bloques -->
      <template v-else>
        <div class="contenu">
          <p class="aide">{{ tf('blocages.explication') }}</p>
          <div v-if="enAttente" class="attente" role="alert">
            <span>{{ t('blocages.attente', { n: fmtNombre(enAttente), plafond: fmtNombre(plafond) }) }}</span>
            <button type="button" class="btn btn-principal" :disabled="occupe" @click="appliquer">{{ t('blocages.appliquer') }}</button>
          </div>
          <p v-if="annonce" class="issue ok" role="status">{{ annonce }}</p>
          <p v-if="etat !== 'chargement' && !bloques.length" class="question">{{ t('blocages.vide') }}</p>
          <ul v-else class="expediteurs">
            <li v-for="b in bloques" :key="b.adresse" class="en-ligne">
              <div class="qui">
                <span class="nom">{{ b.nom || b.adresse }}</span>
                <span v-if="b.nom" class="adresse">{{ b.adresse }}</span>
                <span class="mono sec">{{ t('blocages.depuis', { date: fmtJour(b.depuis) }) }} · {{ t(b.deplaces > 1 ? 'blocages.deplaces' : b.deplaces === 1 ? 'blocages.deplaces1' : 'blocages.deplaces0', { n: fmtNombre(b.deplaces) }) }}</span>
              </div>
              <button type="button" class="btn btn-secondaire petit" :disabled="occupe" @click="debloquer(b.adresse)">{{ t('lettres.debloquer') }}</button>
            </li>
          </ul>
          <template v-if="journal.length">
            <h3>{{ t('blocages.journal') }}</h3>
            <ul class="journal">
              <li v-for="(j, i) in journal" :key="i">
                <span class="mono">{{ fmtDate(j.date * 1000) }}</span>
                <span class="nom-journal">{{ nomDe(j.adresse) }}</span>
                <span class="mono">{{ t(j.nombre > 1 ? 'actions.nbMessages' : 'actions.nbMessages1', { n: fmtNombre(j.nombre) }) }}</span>
              </li>
            </ul>
          </template>
        </div>
      </template>

      <p v-if="erreur" class="erreur" role="alert">{{ erreur }}</p>
      <div class="boutons">
        <button type="button" class="btn btn-secondaire" :disabled="occupe" @click="fermer">{{ t('actions.fermer') }}</button>
        <button v-if="vue === 'expediteurs' && cochees.length" type="button" class="btn btn-principal" :disabled="occupe" @click="seDesinscrire">{{ t(cochees.length > 1 ? 'lettres.seDesinscrire' : 'lettres.seDesinscrire1', { n: fmtNombre(cochees.length) }) }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.voile { position: fixed; inset: 0; z-index: 50; display: flex; align-items: center; justify-content: center; padding: 24px; background: rgba(0, 0, 0, 0.32); }
/* La tete et les boutons restent en place ; le contenu defile entre les deux. */
.fenetre { width: 100%; max-width: 820px; height: 100%; max-height: 860px; overflow: hidden; box-sizing: border-box; padding: 24px; display: flex; flex-direction: column; gap: 12px; border-radius: 16px; background: var(--carte); color: var(--txt); box-shadow: inset 0 0 0 1px var(--trait), 0 16px 48px rgba(0, 0, 0, 0.24); outline: 0; }
.tete { flex: 0 0 auto; display: flex; align-items: center; justify-content: space-between; gap: 16px; flex-wrap: wrap; }
h2 { margin: 0; font-size: 18px; font-weight: 500; }
h3 { margin: 8px 0 0; font-size: 13px; font-weight: 500; color: var(--sec); }
p { margin: 0; }
.onglets { display: inline-flex; padding: 3px; gap: 2px; border-radius: 10px; background: var(--releve); }
.onglets button { min-height: 30px; padding: 0 14px; border: 0; border-radius: 8px; background: transparent; color: var(--sec); font-size: 13px; cursor: pointer; }
.onglets button[aria-selected="true"] { background: var(--carte); color: var(--txt); box-shadow: 0 0 0 1px var(--trait); }
.barre { flex: 0 0 auto; display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.aide { font-size: 13px; line-height: 19px; color: var(--sec); }
.choix { display: inline-flex; align-items: center; gap: 8px; font-size: 13px; color: var(--sec); cursor: pointer; }
.choix input { width: 16px; height: 16px; margin: 0; }
.contenu { flex: 1 1 auto; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 12px; padding-right: 4px; }
.question { font-size: 15px; line-height: 22px; }
.erreur { flex: 0 0 auto; font-size: 13px; line-height: 19px; color: var(--erreur); }
.boutons { flex: 0 0 auto; display: flex; justify-content: flex-end; gap: 8px; flex-wrap: wrap; margin-top: 4px; }
.petit { min-height: 30px; padding: 0 12px; font-size: 13px; }
.expediteurs { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
.expediteurs li { flex: 0 0 auto; display: flex; flex-direction: column; gap: 2px; padding: 10px 0; border-bottom: 1px solid var(--trait); min-width: 0; }
.expediteurs li:last-child { border-bottom: 0; }
.expediteurs li.en-ligne { flex-direction: row; align-items: center; justify-content: space-between; gap: 12px; }
.en-ligne .qui { flex: 1 1 auto; }
.qui { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; min-width: 0; }
.qui input, .sans-case { flex: 0 0 auto; width: 16px; height: 16px; margin: 0; align-self: center; }
.en-ligne .sec { margin-left: 0; }
.nom { font-weight: 500; overflow-wrap: anywhere; }
.adresse { font-size: 13px; color: var(--sec); overflow-wrap: anywhere; }
.pastille { padding: 1px 8px; border-radius: 999px; background: var(--releve); font-size: 12px; color: var(--sec); }
.sec { margin-left: auto; font-size: 12px; color: var(--sec); white-space: nowrap; }
.moyen, .issue, .gestes { margin-left: 24px; font-size: 13px; line-height: 19px; color: var(--sec); }
.moyen.alerte { color: var(--erreur); }
.issue { color: var(--erreur); }
.issue.ok { color: var(--ok, var(--txt)); }
.gestes { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 6px; }
.visite { display: flex; flex-direction: column; gap: 4px; margin-top: 4px; }
.reponse { margin: 0 0 0 24px; padding: 8px 12px; max-height: 132px; overflow-y: auto; border-radius: 8px; background: var(--releve); font-size: 13px; line-height: 19px; color: var(--txt); white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
.suite { flex: 0 0 auto; display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; padding: 12px 0 0; border-top: 1px solid var(--trait); font-size: 13px; }
.fait { flex: 0 0 auto; font-size: 13px; line-height: 19px; color: var(--ok, var(--txt)); }
.attente { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; padding: 12px; border-radius: 10px; background: var(--releve); font-size: 13px; line-height: 19px; }
.journal { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; font-size: 13px; color: var(--sec); }
.journal li { display: flex; align-items: baseline; gap: 12px; }
.nom-journal { flex: 1 1 auto; min-width: 0; overflow-wrap: anywhere; color: var(--txt); }
</style>
