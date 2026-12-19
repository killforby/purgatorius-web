<script setup>
// Fenetre des actions sur des messages choisis d'une boite Outlook.
//
// « indesirables » : deplacement au courrier indesirable, apres un apercu
// (ce qui partira, ce qui ne bouge pas) et une confirmation.
//
// « desinscription » : ce que chaque expediteur propose pour s'en
// desabonner, lu dans son message le plus recent. Quand il annonce la
// desinscription « en un clic », l'application envoie la demande elle-meme,
// apres confirmation ; sinon elle montre le lien ou l'adresse a laquelle
// ecrire. Un lien https peut aussi etre visite d'ici, a la place de la
// personne : la fenetre montre alors ce que le site a repondu, en texte seul.
//
// « blocage » : les expediteurs des messages choisis rejoignent les
// expediteurs bloques du compte, apres confirmation. Rien ne bouge sur le
// moment : leurs prochains messages partiront au courrier indesirable apres
// chaque synchro. Les mails des expediteurs quittes peuvent ensuite partir
// au Purgatoire.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { ClipboardSetText, EventsOn } from '../../wailsjs/runtime/runtime';
import {
  ApercuBlocageOutlook, ApercuIndesirablesOutlook, BloquerExpediteursOutlook, EnvoyerBlocPurgatoire, MettreEnIndesirablesOutlook,
  OuvrirLienDesinscriptionOutlook, PreparerDesinscriptionOutlook, SeDesinscrireOutlook,
} from '../../wailsjs/go/app/App';
import { t } from '../i18n.js';
import { tf } from '../fournisseurs.js';
import { fmtNombre, fmtTaille } from '../format.js';
import { texteErreurAction as texteErreur } from '../erreurs.js';

const props = defineProps({
  compteId: { type: String, required: true },
  type: { type: String, required: true }, // 'indesirables' | 'desinscription' | 'blocage'
  uids: { type: Array, required: true }, // messages choisis (numeros du cache)
});
// change(n) : la boite ou le Purgatoire ont change, la carte est a recharger ;
// n : messages partis de leur dossier (la synchro les retrouve).
const emit = defineEmits(['fermer', 'change']);

const boite = ref(null);
const etat = ref('chargement'); // chargement | pret | encours | fait | erreur
const erreur = ref('');
const visite = ref(''); // expediteur dont le lien est en cours de visite
const occupe = computed(() => etat.value === 'chargement' || etat.value === 'encours' || !!visite.value);

// --- Courrier indesirable ---
const apercu = ref(null); // { nombre, taille, deja, fixes }
const avancement = ref(null); // { etape, faits, total }
const bilan = ref(null); // resultat du deplacement

async function chargerIndesirables() {
  try {
    apercu.value = await ApercuIndesirablesOutlook(props.compteId, props.uids);
    etat.value = 'pret';
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

async function deplacer() {
  etat.value = 'encours';
  avancement.value = null;
  try {
    const r = await MettreEnIndesirablesOutlook(props.compteId, props.uids, apercu.value.nombre);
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
  return t(a.etape === 'deplacement' ? 'actions.deplacement' : 'actions.verificationN', { faits: fmtNombre(a.faits), total: fmtNombre(a.total) });
});

// --- Blocage des expediteurs ---
const aBloquer = ref([]); // { adresse, nom, messages, deja }
const autresBloques = ref(0);
const bloques = ref(-1); // nombre d'expediteurs que la confirmation a bloques (-1 : pas encore)
const nouveaux = computed(() => aBloquer.value.filter((l) => !l.deja));

async function chargerBlocage() {
  try {
    const ap = await ApercuBlocageOutlook(props.compteId, props.uids);
    aBloquer.value = ap.lignes || [];
    autresBloques.value = ap.autres || 0;
    etat.value = 'pret';
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

async function bloquer() {
  if (occupe.value || !nouveaux.value.length) return;
  etat.value = 'encours';
  try {
    bloques.value = await BloquerExpediteursOutlook(props.compteId, nouveaux.value.map((l) => l.adresse));
    etat.value = 'fait';
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

// --- Desinscription ---
const lignes = ref([]); // expediteurs : { expediteur, nom, messages, taille, methode, cible, lien, coche, issue }
const autres = ref(0);
const copie = ref(''); // expediteur dont le lien vient d'etre copie
const purgatoire = ref(null); // { nombre, taille } : mails envoyes au Purgatoire
const cochees = computed(() => lignes.value.filter((l) => l.methode === 'clic' && l.coche && !l.issue));
const quittes = computed(() => lignes.value.filter((l) => l.issue?.ok && l.messages > 0));

async function chargerDesinscription() {
  try {
    const r = await PreparerDesinscriptionOutlook(props.compteId, props.uids);
    if (!r.ok) {
      erreur.value = texteErreur(r.code, r.detail);
      etat.value = 'erreur';
      return;
    }
    // Ce qui peut se faire d'ici d'abord, puis ce qui reste a faire a la main ;
    // dans chaque groupe, l'ordre recu (le plus de messages choisis d'abord).
    const rang = { clic: 0, lien: 1, mail: 2, illisible: 3, aucune: 4 };
    lignes.value = (r.lignes || []).map((l, i) => ({ ...l, coche: l.methode === 'clic', issue: null, page: null, ordre: i }))
      .sort((x, y) => (rang[x.methode] ?? 5) - (rang[y.methode] ?? 5) || x.ordre - y.ordre);
    autres.value = r.autres || 0;
    etat.value = 'pret';
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

async function seDesinscrire() {
  const voulus = cochees.value.map((l) => l.expediteur);
  if (!voulus.length) return;
  etat.value = 'encours';
  try {
    const res = await SeDesinscrireOutlook(props.compteId, voulus);
    for (const r of res || []) {
      const l = lignes.value.find((x) => x.expediteur === r.expediteur);
      if (l) l.issue = r;
    }
    etat.value = 'pret';
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}
function texteIssue(i) {
  if (i.ok) return t('actions.issue.ok');
  if (i.code === 'refus') return t('actions.issue.refus', { detail: i.detail || '' });
  return t('actions.issue.' + (['redirection', 'adresse', 'reseau', 'inconnu'].includes(i.code) ? i.code : 'reseau'));
}

// Visite du lien a la place de la personne : la ligne montre ensuite ce que
// le site a repondu. Site injoignable : le bouton reste, pour reessayer.
async function ouvrirLien(l) {
  if (occupe.value) return;
  visite.value = l.expediteur;
  try {
    const r = await OuvrirLienDesinscriptionOutlook(props.compteId, l.expediteur);
    l.page = r;
    if (r.code !== 'reseau') l.ouvrable = false;
  } catch (e) {
    l.page = { ok: false, code: 'reseau' };
  } finally {
    visite.value = '';
  }
}
function texteVisite(p) {
  if (p.code === 'refus') return t('actions.visite.refus', { detail: p.detail || '' });
  return t('actions.visite.' + (['redirection', 'adresse', 'reseau', 'inconnu'].includes(p.code) ? p.code : 'reseau'));
}

async function copier(l) {
  try {
    await ClipboardSetText(l.methode === 'mail' ? l.cible : l.lien);
    copie.value = l.expediteur;
  } catch (_) { /* le texte reste selectionnable a la main */ }
}

// Les mails des expediteurs quittes partent au Purgatoire : tout ce que la
// carte montre d'eux, tous dossiers confondus.
async function envoyerAuPurgatoire() {
  etat.value = 'encours';
  const total = { nombre: 0, taille: 0 };
  try {
    for (const l of quittes.value) {
      const lot = await EnvoyerBlocPurgatoire(props.compteId, { chemin: [{ axe: 'expediteur', valeur: l.expediteur, exclure: [] }], boite: '', lecture: '', nombre: 0, taille: 0, recherche: '', texte: false });
      total.nombre += lot.nombre || 0;
      total.taille += lot.taille || 0;
      l.messages = 0;
    }
    purgatoire.value = total;
    etat.value = 'pret';
    emit('change', 0);
  } catch (e) {
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

function fermer() { if (!occupe.value) emit('fermer'); }
// Tant que la fenetre est ouverte, elle a le clavier (ecoute au niveau du
// document : le focus peut se retrouver hors d'elle quand le bouton actif
// disparait). Echap ferme ; Tab reste dans la fenetre.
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
// Le bouton qui avait le focus a disparu (action faite) : le focus revient
// sur la fenetre.
watch([etat, visite], async () => {
  await nextTick();
  if (boite.value && !boite.value.contains(document.activeElement)) boite.value.focus();
});

let desabonner = null;
onMounted(async () => {
  desabonner = EventsOn('corbeille:progression', (ev) => {
    if (ev && ev.compte === props.compteId && etat.value === 'encours' && props.type === 'indesirables') avancement.value = ev;
  });
  document.addEventListener('keydown', touche, true);
  if (props.type === 'indesirables') chargerIndesirables();
  else if (props.type === 'blocage') chargerBlocage();
  else chargerDesinscription();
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
    <div ref="boite" class="fenetre" role="dialog" aria-modal="true" aria-labelledby="titre-actions" tabindex="-1" :aria-busy="occupe">
      <h2 id="titre-actions">{{ tf(type === 'indesirables' ? 'actions.indesirables.titre' : type === 'blocage' ? 'blocages.titre' : 'actions.desinscription.titre') }}</h2>

      <!-- Courrier indesirable -->
      <template v-if="type === 'indesirables'">
        <div class="contenu">
        <p v-if="etat === 'chargement'" class="aide" role="status">{{ t('actions.lecture') }}</p>
        <template v-else-if="apercu && etat === 'pret'">
          <p v-if="apercu.nombre" class="question">{{ tf(apercu.nombre > 1 ? 'actions.indesirables.question' : 'actions.indesirables.question1', { n: fmtNombre(apercu.nombre), taille: fmtTaille(apercu.taille) }) }}</p>
          <p v-else class="question">{{ tf('actions.indesirables.rien') }}</p>
          <ul class="notes">
            <li v-if="apercu.deja">{{ t(apercu.deja > 1 ? 'actions.indesirables.deja' : 'actions.indesirables.deja1', { n: fmtNombre(apercu.deja) }) }}</li>
            <li v-if="apercu.fixes">{{ t(apercu.fixes > 1 ? 'actions.indesirables.fixes' : 'actions.indesirables.fixes1', { n: fmtNombre(apercu.fixes) }) }}</li>
            <li v-if="apercu.nombre">{{ tf('actions.indesirables.delai') }}</li>
            <li v-if="apercu.nombre">{{ tf('actions.indesirables.blocage') }}</li>
          </ul>
        </template>
        <p v-else-if="etat === 'encours'" class="aide" role="status">{{ texteAvancement }}</p>
        <template v-else-if="etat === 'fait' && bilan">
          <p class="question" role="status">{{ tf(bilan.deplaces > 1 ? 'actions.indesirables.fait' : bilan.deplaces ? 'actions.indesirables.fait1' : 'actions.indesirables.fait0', { n: fmtNombre(bilan.deplaces), taille: fmtTaille(bilan.taille) }) }}</p>
          <ul class="notes">
            <li v-if="bilan.absents">{{ t('actions.indesirables.absents', { n: fmtNombre(bilan.absents) }) }}</li>
            <li v-if="bilan.ambigus">{{ t('corbeille.ambigusMs', { n: fmtNombre(bilan.ambigus) }) }}</li>
            <li v-if="bilan.refuses">{{ tf('corbeille.refusesMs', { n: fmtNombre(bilan.refuses) }) }}</li>
            <li v-if="bilan.deplaces">{{ t('actions.indesirables.synchro') }}</li>
          </ul>
        </template>
        <p v-if="erreur" class="erreur" role="alert">{{ erreur }}</p>
        </div>
        <div class="boutons">
          <button type="button" class="btn btn-secondaire" :disabled="occupe" @click="fermer">{{ t(etat === 'fait' || !apercu?.nombre ? 'actions.fermer' : 'actions.annuler') }}</button>
          <button v-if="etat === 'pret' && apercu?.nombre" type="button" class="btn btn-principal" @click="deplacer">{{ tf('actions.indesirables.confirmer') }}</button>
        </div>
      </template>

      <!-- Blocage des expediteurs -->
      <template v-else-if="type === 'blocage'">
        <div class="contenu">
          <p v-if="etat === 'chargement'" class="aide" role="status">{{ t('actions.lecture') }}</p>
          <template v-else-if="etat === 'fait'">
            <p class="question" role="status">{{ t(bloques > 1 ? 'blocages.bloques' : bloques === 1 ? 'blocages.bloques1' : 'blocages.bloques0', { n: fmtNombre(bloques) }) }}</p>
            <ul class="notes">
              <li>{{ t('blocages.note.gestion') }}</li>
            </ul>
          </template>
          <template v-else-if="etat !== 'erreur' || aBloquer.length">
            <p v-if="!aBloquer.length" class="question">{{ t('blocages.personne') }}</p>
            <template v-else>
              <p class="question">{{ t(nouveaux.length > 1 ? 'blocages.question' : nouveaux.length === 1 ? 'blocages.question1' : aBloquer.length === 1 ? 'blocages.question0un' : 'blocages.question0', { n: fmtNombre(nouveaux.length) }) }}</p>
              <ul class="expediteurs">
                <li v-for="l in aBloquer" :key="l.adresse">
                  <div class="qui">
                    <span class="nom">{{ l.nom || l.adresse }}</span>
                    <span v-if="l.nom" class="adresse">{{ l.adresse }}</span>
                    <span class="mono sec">{{ l.deja ? t('blocages.deja') : t(l.messages > 1 ? 'actions.nbMessages' : 'actions.nbMessages1', { n: fmtNombre(l.messages) }) }}</span>
                  </div>
                </li>
              </ul>
              <p v-if="autresBloques" class="aide">{{ t(autresBloques > 1 ? 'actions.desinscription.autres' : 'actions.desinscription.autres1', { n: fmtNombre(autresBloques) }) }}</p>
              <ul v-if="nouveaux.length" class="notes">
                <li>{{ t('blocages.note.effet') }}</li>
                <li>{{ t('blocages.note.existants') }}</li>
                <li>{{ tf('actions.indesirables.delai') }}</li>
                <li>{{ t('blocages.note.gestion') }}</li>
              </ul>
            </template>
          </template>
          <p v-if="erreur" class="erreur" role="alert">{{ erreur }}</p>
        </div>
        <div class="boutons">
          <button type="button" class="btn btn-secondaire" :disabled="occupe" @click="fermer">{{ t(etat === 'fait' || !nouveaux.length ? 'actions.fermer' : 'actions.annuler') }}</button>
          <button v-if="etat === 'pret' && nouveaux.length" type="button" class="btn btn-principal" @click="bloquer">{{ t(nouveaux.length > 1 ? 'blocages.confirmer' : 'blocages.confirmer1') }}</button>
        </div>
      </template>

      <!-- Desinscription -->
      <template v-else>
        <div class="contenu">
        <p v-if="etat === 'chargement'" class="aide" role="status">{{ t('actions.desinscription.lecture') }}</p>
        <template v-else-if="etat !== 'erreur' || lignes.length">
          <p v-if="!lignes.length" class="question">{{ t('actions.desinscription.rien') }}</p>
          <ul v-else class="expediteurs">
            <li v-for="l in lignes" :key="l.expediteur">
              <label class="qui">
                <input v-if="l.methode === 'clic'" v-model="l.coche" type="checkbox" :disabled="!!l.issue || occupe" :aria-label="t('actions.desinscription.cocher', { nom: l.nom || l.expediteur })">
                <span v-else class="sans-case" aria-hidden="true" />
                <span class="nom">{{ l.nom || l.expediteur }}</span>
                <span v-if="l.nom" class="adresse">{{ l.expediteur }}</span>
                <span class="mono sec">{{ t(l.messages > 1 ? 'actions.nbMessages' : 'actions.nbMessages1', { n: fmtNombre(l.messages) }) }} · {{ fmtTaille(l.taille) }}</span>
              </label>
              <p v-if="l.issue" class="issue" :class="{ ok: l.issue.ok }" role="status">{{ texteIssue(l.issue) }}</p>
              <p v-else-if="l.methode === 'clic'" class="moyen">{{ t('actions.desinscription.clic', { site: l.cible }) }}</p>
              <template v-else-if="l.methode === 'lien' || l.methode === 'mail'">
                <p class="moyen">{{ tf(l.methode === 'mail' ? 'actions.desinscription.mail' : l.ouvrable || l.page ? 'actions.desinscription.lienOuvrable' : 'actions.desinscription.lien') }}</p>
                <p class="cible">
                  <span class="texte-cible">{{ l.methode === 'lien' ? l.lien : l.cible }}</span>
                  <button type="button" class="lien" @click="copier(l)">{{ t(copie === l.expediteur ? 'actions.copie' : 'actions.copier') }}</button>
                </p>
                <!-- Ce que le site a repondu a la visite du lien : texte seul. -->
                <div v-if="l.page" class="visite" role="status">
                  <template v-if="l.page.ok && l.page.texte">
                    <p class="moyen">{{ t('actions.visite.reponse', { site: l.page.site }) }}</p>
                    <p class="reponse">{{ l.page.texte }}{{ l.page.tronque ? ' […]' : '' }}</p>
                    <p class="moyen">{{ t('actions.visite.aLire') }}</p>
                  </template>
                  <p v-else-if="l.page.ok" class="moyen">{{ t('actions.visite.sansTexte', { site: l.page.site }) }}</p>
                  <p v-else class="issue">{{ texteVisite(l.page) }}</p>
                </div>
                <p v-if="visite === l.expediteur" class="moyen" role="status">{{ t('actions.visite.encours', { site: l.cible }) }}</p>
                <p v-else-if="l.ouvrable" class="ouvrir">
                  <button type="button" class="btn btn-secondaire" :disabled="occupe" @click="ouvrirLien(l)">{{ t(l.page ? 'actions.visite.reessayer' : 'actions.visite.bouton') }}</button>
                </p>
              </template>
              <p v-else class="moyen">{{ t(l.methode === 'illisible' ? 'actions.desinscription.illisible' : 'actions.desinscription.aucune') }}</p>
            </li>
          </ul>
          <p v-if="autres" class="aide">{{ t(autres > 1 ? 'actions.desinscription.autres' : 'actions.desinscription.autres1', { n: fmtNombre(autres) }) }}</p>
          <p v-if="cochees.length" class="aide">{{ tf('actions.desinscription.avertissement') }}</p>
        </template>
        <p v-if="etat === 'encours'" class="aide" role="status">{{ t('actions.desinscription.encours') }}</p>
        <p v-if="erreur" class="erreur" role="alert">{{ erreur }}</p>
        </div>
        <!-- Hors de la zone qui defile : toujours sous les yeux. -->
        <div v-if="quittes.length" class="suite">
          <span>{{ t('actions.desinscription.suite') }}</span>
          <button type="button" class="btn btn-secondaire" :disabled="occupe" @click="envoyerAuPurgatoire">{{ t('actions.desinscription.purgatoire') }}</button>
        </div>
        <p v-if="purgatoire" class="fait" role="status">{{ t(purgatoire.nombre > 1 ? 'purgatoire.envoyes' : 'purgatoire.envoyes1', { n: fmtNombre(purgatoire.nombre), taille: fmtTaille(purgatoire.taille) }) }}</p>
        <div class="boutons">
          <button type="button" class="btn btn-secondaire" :disabled="occupe" @click="fermer">{{ t('actions.fermer') }}</button>
          <button v-if="cochees.length" type="button" class="btn btn-principal" :disabled="occupe" @click="seDesinscrire">{{ t(cochees.length > 1 ? 'actions.desinscription.confirmer' : 'actions.desinscription.confirmer1', { n: fmtNombre(cochees.length) }) }}</button>
        </div>
      </template>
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
.notes { margin: 0; padding: 0 0 0 18px; display: flex; flex-direction: column; gap: 4px; font-size: 13px; line-height: 19px; color: var(--sec); }
.notes:empty { display: none; }
.erreur { font-size: 13px; line-height: 19px; color: var(--erreur); }
.boutons { flex: 0 0 auto; display: flex; justify-content: flex-end; gap: 8px; flex-wrap: wrap; margin-top: 4px; }
.expediteurs { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
.expediteurs li { flex: 0 0 auto; display: flex; flex-direction: column; gap: 2px; padding: 10px 0; border-bottom: 1px solid var(--trait); min-width: 0; }
.expediteurs li:last-child { border-bottom: 0; }
.qui { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; min-width: 0; }
.qui input, .sans-case { flex: 0 0 auto; width: 16px; height: 16px; margin: 0; align-self: center; }
.nom { font-weight: 500; overflow-wrap: anywhere; }
.adresse { font-size: 13px; color: var(--sec); overflow-wrap: anywhere; }
.sec { margin-left: auto; font-size: 12px; color: var(--sec); white-space: nowrap; }
.moyen, .issue, .cible { margin-left: 24px; font-size: 13px; line-height: 19px; color: var(--sec); }
.issue { color: var(--erreur); }
.issue.ok { color: var(--ok, var(--txt)); }
.cible { display: flex; align-items: baseline; gap: 8px; min-width: 0; }
.texte-cible { flex: 1 1 auto; min-width: 0; font-family: var(--mono); font-size: 12px; color: var(--txt); overflow-wrap: anywhere; user-select: text; max-height: 58px; overflow-y: auto; }
.visite { display: flex; flex-direction: column; gap: 4px; margin-top: 4px; }
.reponse { margin: 0 0 0 24px; padding: 8px 12px; max-height: 132px; overflow-y: auto; border-radius: 8px; background: var(--releve); font-size: 13px; line-height: 19px; color: var(--txt); white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
.ouvrir { margin: 6px 0 0 24px; }
.ouvrir .btn { min-height: 32px; padding: 0 12px; font-size: 13px; }
.lien { flex: 0 0 auto; padding: 0; border: 0; background: none; color: var(--sec); font-size: 13px; text-decoration: underline; cursor: pointer; }
.lien:hover { color: var(--txt); }
.suite { flex: 0 0 auto; display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; padding: 12px 0 0; border-top: 1px solid var(--trait); font-size: 13px; }
.fait { flex: 0 0 auto; font-size: 13px; line-height: 19px; color: var(--ok, var(--txt)); }
</style>
