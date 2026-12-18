<script setup>
import { computed, onBeforeUnmount, reactive, ref } from 'vue';
import {
  TesterConnexion, AjouterCompte, DemarrerConnexionMicrosoft, AttendreConnexionMicrosoft, TerminerConnexionMicrosoft,
  AnnulerConnexionMicrosoft, TesterConnexionMicrosoft,
} from '../../wailsjs/go/app/App';
import { BrowserOpenURL, ClipboardSetText } from '../../wailsjs/runtime/runtime';
import { langue, t } from '../i18n.js';
import { fmtNombre } from '../format.js';
import { COULEURS_COMPTE } from '../couleurs.js';
import ConnexionImap from '../composants/ConnexionImap.vue';

const emit = defineEmits(['cree', 'annuler']);
// reconnexion : compte Outlook dont l'acces a expire ({ nom, adresse,
// couleur }). L'ecran s'ouvre alors deja rempli, messagerie et adresse
// figees : il ne reste qu'a se connecter chez Microsoft. Enregistrer un compte
// de meme adresse le met a jour, carte et Purgatoire gardes.
const props = defineProps({ reconnexion: { type: Object, default: null } });

const nom = ref(props.reconnexion?.nom || '');
const adresse = ref(props.reconnexion?.adresse || '');
const mdp = ref('');
const couleur = ref(props.reconnexion?.couleur || '#60A5FA');
const etat = ref('saisie'); // saisie | test | ok
const erreur = ref('');
const messages = ref(0);

const pastilles = COULEURS_COMPTE;

const pret = computed(() => adresse.value.trim() && mdp.value.replace(/\s/g, '').length >= 16 && etat.value === 'saisie');

function ouvrir(url) { BrowserOpenURL(url); }

// Fournisseur de la boite : Gmail (mot de passe d'application, ci-dessous),
// Microsoft (Outlook, Hotmail, Live), dont la connexion se fait sur une page
// de Microsoft : par code d'appareil, ou par adresse collee si Microsoft
// refuse le code a l'identifiant d'application ; ou une autre messagerie, en
// IMAP par mot de passe (Orange, Free, Infomaniak... voir ConnexionImap).
const fournisseur = ref(props.reconnexion ? 'microsoft' : 'gmail');
// Boite IMAP generique : son controle est en cours ou son bilan est affiche.
const imapOccupe = ref(false);
// etape : repos | demarrage | code | adresse | controle | bilan | ajout
const ms = reactive({ etape: 'repos', codeUtilisateur: '', page: '', restant: 0, url: '', collee: '', note: '', copie: false, bilan: null });
let tentative = 0; // une reponse arrivee apres un abandon est ignoree
let minuterie = null;

const adresseValide = computed(() => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(adresse.value.trim()));
// Saisie figee pendant un test Gmail, une connexion Microsoft ou le controle
// d'une boite IMAP.
const occupe = computed(() => etat.value !== 'saisie' || ms.etape !== 'repos' || imapOccupe.value);
const exempleAdresse = computed(() => ({ gmail: 'prenom.nom@gmail.com', microsoft: 'prenom.nom@hotmail.com' })[fournisseur.value] || 'prenom.nom@orange.fr');
const etiquetteAdresse = computed(() => t({ gmail: 'profil.adresse', microsoft: 'profil.adresseMicrosoft' }[fournisseur.value] || 'imap.adresse'));
const restant = computed(() => Math.floor(ms.restant / 60) + ':' + String(ms.restant % 60).padStart(2, '0'));
const dossiersCarte = computed(() => (ms.bilan?.dossiers || []).filter((d) => d.compte).length);
const lienAideImap = computed(() => langue.value === 'fr'
  ? 'https://support.microsoft.com/fr-FR/Outlook/pop-imap-and-smtp-settings-for-outlook-com'
  : 'https://support.microsoft.com/topic/8361e398-8af4-4e97-b147-6c6c4ac95353');

function texteErreurMs(r) {
  if (r.code === 'autre' || r.code === 'ms_refus') return t('erreur.' + r.code, { detail: r.detail });
  if (r.code === 'reseau') return t('erreur.ms_reseau');
  return t('erreur.' + r.code);
}

function arreterMinuterie() {
  if (minuterie) clearInterval(minuterie);
  minuterie = null;
}

function passerParAdresse(url, detail) {
  arreterMinuterie();
  Object.assign(ms, { etape: 'adresse', url, collee: '', note: detail || '', copie: false });
}

async function connecterMs() {
  const moi = ++tentative;
  erreur.value = '';
  Object.assign(ms, { etape: 'demarrage', note: '', bilan: null });
  const d = await DemarrerConnexionMicrosoft(adresse.value);
  if (moi !== tentative) return;
  if (d.code) { ms.etape = 'repos'; erreur.value = texteErreurMs(d); return; }
  if (d.mode === 'adresse') { passerParAdresse(d.url, d.detail); return; }
  Object.assign(ms, { etape: 'code', codeUtilisateur: d.codeUtilisateur, page: d.adresse, restant: d.expireSecondes });
  arreterMinuterie();
  minuterie = setInterval(() => { if (ms.restant > 0) ms.restant -= 1; }, 1000);
  const r = await AttendreConnexionMicrosoft();
  if (moi !== tentative) return;
  arreterMinuterie();
  if (r.ok) { await controlerMs(moi); return; }
  if (r.code === 'bascule') { passerParAdresse(r.url, r.detail); return; }
  ms.etape = 'repos';
  if (r.code !== 'annulee') erreur.value = texteErreurMs(r);
}

async function terminerMs() {
  const moi = tentative;
  erreur.value = '';
  const r = await TerminerConnexionMicrosoft(ms.collee);
  if (moi !== tentative) return;
  if (r.ok) { await controlerMs(moi); return; }
  erreur.value = texteErreurMs(r); // la demande reste ouverte : nouvel essai possible
}

// Connexion acceptee par Microsoft : reste a verifier que la boite repond en
// IMAP, et a montrer ce qu'elle contient.
async function controlerMs(moi) {
  ms.etape = 'controle';
  const r = await TesterConnexionMicrosoft(adresse.value);
  if (moi !== tentative) return;
  if (!r.ok) {
    await AnnulerConnexionMicrosoft();
    ms.etape = 'repos';
    erreur.value = texteErreurMs(r);
    return;
  }
  ms.bilan = r;
  ms.etape = 'bilan';
}

async function enregistrerMs() {
  erreur.value = '';
  ms.etape = 'ajout';
  try {
    await AjouterCompte({ nom: nom.value, adresse: adresse.value, couleur: couleur.value, motDePasse: '', fournisseur: 'microsoft' });
    tentative += 1;
    emit('cree');
  } catch (e) {
    ms.etape = 'bilan';
    erreur.value = t('erreur.ms_enregistrement', { detail: String(e) });
  }
}

// Abandon de la connexion Microsoft en cours (retour a la saisie).
async function recommencerMs() {
  tentative += 1;
  arreterMinuterie();
  erreur.value = '';
  Object.assign(ms, { etape: 'repos', collee: '', note: '', bilan: null });
  await AnnulerConnexionMicrosoft();
}

async function copierPage() {
  try { await ClipboardSetText(ms.url); ms.copie = true; } catch { ms.copie = false; }
}

function quitter() {
  if (ms.etape !== 'repos') recommencerMs();
  emit('annuler');
}

onBeforeUnmount(() => {
  arreterMinuterie();
  // Jetons obtenus mais compte non enregistre : ils quittent la memoire.
  if (ms.etape !== 'repos') { tentative += 1; AnnulerConnexionMicrosoft(); }
});

async function valider() {
  erreur.value = '';
  etat.value = 'test';
  const r = await TesterConnexion(adresse.value, mdp.value);
  if (!r.ok) {
    etat.value = 'saisie';
    erreur.value = r.code === 'autre' ? t('erreur.autre', { detail: r.detail }) : t('erreur.' + r.code);
    return;
  }
  messages.value = r.messages;
  etat.value = 'ok';
  try {
    await AjouterCompte({ nom: nom.value, adresse: adresse.value, couleur: couleur.value, motDePasse: mdp.value });
    mdp.value = '';
    emit('cree');
  } catch (e) {
    etat.value = 'saisie';
    erreur.value = t('erreur.coffre', { detail: String(e) });
  }
}
</script>

<template>
  <div class="profil">
    <header>
      <button type="button" class="retour" @click="quitter">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M15 6l-6 6 6 6" /></svg>
        {{ t('commun.retour') }}
      </button>
      <h1>{{ t(reconnexion ? 'ms.reconnecter' : 'profil.titre') }}</h1>
    </header>
    <div class="corps">
      <form class="formulaire" @submit.prevent="fournisseur === 'gmail' && valider()">
        <fieldset v-if="!reconnexion">
          <legend class="etiquette">{{ t('profil.fournisseur') }}</legend>
          <div class="modes">
            <label class="mode" :class="{ actif: fournisseur === 'gmail' }"><input v-model="fournisseur" type="radio" name="fournisseur" value="gmail" :disabled="occupe" />
              <span><span class="etiquette">Gmail</span><br /><span class="sec">{{ t('profil.fournisseurGmail') }}</span></span>
            </label>
            <label class="mode" :class="{ actif: fournisseur === 'microsoft' }"><input v-model="fournisseur" type="radio" name="fournisseur" value="microsoft" :disabled="occupe" />
              <span><span class="etiquette">Outlook, Hotmail, Live</span><br /><span class="sec">{{ t('profil.fournisseurMicrosoft') }}</span></span>
            </label>
            <label class="mode" :class="{ actif: fournisseur === 'imap' }"><input v-model="fournisseur" type="radio" name="fournisseur" value="imap" :disabled="occupe" />
              <span><span class="etiquette">{{ t('imap.titre') }}</span><br /><span class="sec">{{ t('profil.fournisseurImap') }}</span></span>
            </label>
          </div>
        </fieldset>
        <div class="ligne-deux">
          <label class="groupe"><span class="etiquette">{{ t('profil.nom') }}</span>
            <input v-model="nom" class="champ" type="text" :placeholder="t('profil.nomExemple')" autocomplete="off" />
          </label>
          <label class="groupe"><span class="etiquette">{{ etiquetteAdresse }}</span>
            <!-- Ce champ n'est pas un identifiant de connexion a Purgatorius :
                 les gestionnaires de mots de passe n'ont rien a y ecrire. -->
            <input v-model="adresse" class="champ" type="email" name="adresse-boite" :placeholder="exempleAdresse"
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore="true" data-form-type="other" required :readonly="!!reconnexion || ms.etape !== 'repos' || imapOccupe" />
          </label>
        </div>
        <fieldset>
          <legend class="etiquette">{{ t('profil.couleur') }}</legend>
          <div class="couleurs">
            <button v-for="p in pastilles" :key="p.hex" type="button" class="pastille" :aria-label="t('profil.couleurs.' + p.cle)"
              :aria-pressed="couleur.toLowerCase() === p.hex.toLowerCase()" :style="{ background: p.hex }" @click="couleur = p.hex" />
            <span class="separateur" aria-hidden="true" />
            <label class="libre">
              <input v-model="couleur" type="color" />
              {{ t('profil.autreCouleur') }}
            </label>
            <span class="mono aide">{{ couleur }}</span>
          </div>
        </fieldset>
        <template v-if="fournisseur === 'gmail'">
        <fieldset>
          <legend class="etiquette">{{ t('profil.connexion') }}</legend>
          <div class="modes">
            <label class="mode actif"><input type="radio" name="mode" checked />
              <span><span class="etiquette">{{ t('profil.modeMdp') }}</span><br /><span class="sec">{{ t('profil.modeMdpAide') }}</span></span>
            </label>
            <label class="mode"><input type="radio" name="mode" disabled />
              <span><span class="etiquette">{{ t('profil.modeOauth') }}</span><br /><span class="sec">{{ t('profil.modeOauthAide') }}</span></span>
            </label>
          </div>
        </fieldset>
        <label class="groupe"><span class="etiquette">{{ t('profil.mdp') }}</span>
          <!-- new-password : le navigateur n'y remet pas le mot de passe
               enregistre pour la page de connexion de la version web. -->
          <input v-model="mdp" class="champ mono mdp" type="password" autocomplete="new-password" data-1p-ignore data-lpignore="true" data-bwignore="true" data-form-type="other" spellcheck="false" required />
          <span class="aide">{{ t('profil.mdpAide') }}</span>
        </label>
        <p v-if="erreur" class="erreur" role="alert">{{ erreur }}</p>
        <p v-else-if="etat === 'test'" class="statut" role="status">{{ t('profil.test') }}</p>
        <p v-else-if="etat === 'ok'" class="statut ok" role="status">{{ t('profil.ok', { n: fmtNombre(messages) }) }}</p>
        <div class="actions">
          <button type="button" class="btn btn-secondaire" @click="emit('annuler')">{{ t('commun.annuler') }}</button>
          <button type="submit" class="btn btn-principal" :disabled="!pret">{{ t('profil.tester') }}</button>
        </div>
        </template>

        <ConnexionImap v-else-if="fournisseur === 'imap'" :nom="nom" :adresse="adresse" :couleur="couleur" :adresse-valide="adresseValide"
          @occupe="imapOccupe = $event" @cree="emit('cree')" @annuler="quitter" />

        <template v-else>
        <section class="ms" aria-live="polite">
          <span class="etiquette">{{ t('profil.connexion') }}</span>
          <p v-if="ms.etape === 'repos'" class="sec">{{ t(reconnexion ? 'ms.reconnexionIntro' : 'ms.intro') }}</p>
          <p v-else-if="ms.etape === 'demarrage'" class="statut" role="status">{{ t('ms.demarrage') }}</p>

          <div v-else-if="ms.etape === 'code'" class="ms-bloc">
            <p>{{ t('ms.codePage') }}</p>
            <p class="mono ms-page">{{ ms.page }}</p>
            <p>{{ t('ms.codeSaisir') }}</p>
            <p class="mono ms-code">{{ ms.codeUtilisateur }}</p>
            <p class="sec">{{ t('ms.codeCompte', { adresse: adresse.trim() }) }}</p>
            <p class="statut" role="status">{{ t('ms.attente', { d: restant }) }}</p>
          </div>

          <div v-else-if="ms.etape === 'adresse'" class="ms-bloc">
            <p v-if="ms.note" class="note">{{ t('ms.adresseRepli') }}<br /><span class="mono ms-detail">{{ ms.note }}</span></p>
            <p>{{ t('ms.adresseOuvrir') }}</p>
            <textarea class="champ mono ms-url" readonly rows="5" :value="ms.url" :aria-label="t('ms.adressePage')" @focus="$event.target.select()" />
            <div class="ms-boutons">
              <button type="button" class="btn btn-secondaire" @click="ouvrir(ms.url)">{{ t('ms.ouvrir') }}</button>
              <button type="button" class="btn btn-secondaire" @click="copierPage">{{ ms.copie ? t('ms.copiee') : t('ms.copier') }}</button>
            </div>
            <p>{{ t('ms.adresseColler') }}</p>
            <label class="groupe"><span class="etiquette">{{ t('ms.adresseCollee') }}</span>
              <input v-model="ms.collee" class="champ mono" type="text" placeholder="https://localhost/?code=…" autocomplete="off" spellcheck="false"
                @keydown.enter.prevent="ms.collee.trim() && terminerMs()" />
            </label>
          </div>

          <p v-else-if="ms.etape === 'controle'" class="statut" role="status">{{ t('ms.controle') }}</p>

          <div v-else-if="ms.bilan" class="ms-bloc">
            <p class="statut ok" role="status">{{ t('ms.bilan', { n: fmtNombre(ms.bilan.messages), d: dossiersCarte }) }}</p>
            <table class="ms-dossiers">
              <thead><tr><th>{{ t('ms.colDossier') }}</th><th>{{ t('ms.colRole') }}</th><th class="nombre">{{ t('ms.colMessages') }}</th><th>{{ t('ms.colCarte') }}</th></tr></thead>
              <tbody>
                <tr v-for="d in ms.bilan.dossiers" :key="d.nom" :class="{ hors: !d.compte }">
                  <td>{{ d.nom }}</td>
                  <td>{{ t('ms.role.' + (d.role || 'autre')) }}</td>
                  <td class="mono nombre">{{ d.messages < 0 ? t('ms.nonCompte') : fmtNombre(d.messages) }}</td>
                  <td>{{ d.compte ? t('ms.oui') : t('ms.non') }}</td>
                </tr>
              </tbody>
            </table>
            <details class="ms-technique">
              <summary>{{ t('ms.technique') }}</summary>
              <p class="mono">{{ (ms.bilan.capacites || []).join(' ') }}</p>
              <ul class="mono"><li v-for="d in ms.bilan.dossiers" :key="d.nom">{{ d.nom }} : {{ (d.attributs || []).join(' ') || '∅' }}</li></ul>
            </details>
            <p class="sec">{{ t('ms.bilanSuite') }}</p>
          </div>
        </section>
        <p v-if="erreur" class="erreur" role="alert">{{ erreur }}</p>
        <div class="actions">
          <button v-if="ms.etape === 'repos' || ms.etape === 'demarrage'" type="button" class="btn btn-secondaire" @click="quitter">{{ t('commun.annuler') }}</button>
          <button v-else type="button" class="btn btn-secondaire" :disabled="ms.etape === 'ajout'" @click="recommencerMs">{{ t('ms.recommencer') }}</button>
          <button v-if="ms.etape === 'repos' || ms.etape === 'demarrage'" type="button" class="btn btn-principal" :disabled="!adresseValide || ms.etape !== 'repos'" @click="connecterMs">{{ t('ms.connecter') }}</button>
          <button v-else-if="ms.etape === 'adresse'" type="button" class="btn btn-principal" :disabled="!ms.collee.trim()" @click="terminerMs">{{ t('ms.valider') }}</button>
          <button v-else-if="ms.etape === 'bilan' || ms.etape === 'ajout'" type="button" class="btn btn-principal" :disabled="ms.etape === 'ajout'" @click="enregistrerMs">{{ t('ms.enregistrer') }}</button>
        </div>
        </template>
      </form>
      <aside v-if="fournisseur === 'microsoft'" class="guide">
        <h2>{{ t('ms.guideTitre') }}</h2>
        <ol>
          <li>{{ t('ms.guide1') }}<br /><span class="chemin">{{ t('ms.guide1Chemin') }}</span><br /><a href="#" @click.prevent="ouvrir(lienAideImap)">{{ t('ms.guide1Lien') }}</a></li>
          <li>{{ t('ms.guide2') }}</li>
          <li>{{ t('ms.guide3') }}</li>
        </ol>
        <p class="note">{{ t('ms.guideNote') }}</p>
      </aside>
      <aside v-else-if="fournisseur === 'imap'" class="guide">
        <h2>{{ t('imap.guideTitre') }}</h2>
        <ol>
          <li>{{ t('imap.guideOrange') }}</li>
          <li>{{ t('imap.guideFree') }}</li>
          <li>{{ t('imap.guideInfomaniak') }}</li>
          <li>{{ t('imap.guideAutre') }}</li>
        </ol>
        <p class="note">{{ t('imap.guideNote') }}</p>
      </aside>
      <aside v-else class="guide">
        <h2>{{ t('profil.guideTitre') }}</h2>
        <ol>
          <li>{{ t('profil.guide1') }}<br /><a href="#" @click.prevent="ouvrir('https://myaccount.google.com/signinoptions/twosv')">{{ t('profil.guide1Lien') }}</a></li>
          <li>{{ t('profil.guide2') }}<br /><a href="#" @click.prevent="ouvrir('https://myaccount.google.com/apppasswords')">{{ t('profil.guide2Lien') }}</a></li>
          <li>{{ t('profil.guide3') }}</li>
        </ol>
        <p class="note">{{ t('profil.guideNote') }}</p>
      </aside>
    </div>
  </div>
</template>

<style scoped>
/* Adresse figee : pendant une connexion Microsoft, ou pour une reconnexion. */
.champ[readonly] { color: var(--sec); }
.profil { min-height: 100vh; display: flex; flex-direction: column; }
header { display: flex; align-items: center; gap: 16px; min-height: 56px; padding: 0 24px; border-bottom: 1px solid var(--trait); background: var(--carte); }
.retour { display: inline-flex; align-items: center; gap: 8px; min-height: 32px; border: 0; background: transparent; color: var(--sec); font-size: 14px; padding: 0; }
h1 { margin: 0; font-size: 16px; font-weight: 500; }
.corps { flex-grow: 1; display: flex; flex-wrap: wrap; gap: 24px; padding: 32px 24px; max-width: 1120px; width: 100%; margin: 0 auto; box-sizing: border-box; align-items: flex-start; }
.formulaire { flex: 999 1 520px; min-width: 0; background: var(--carte); border-radius: 16px; padding: 32px; display: flex; flex-direction: column; gap: 24px; box-sizing: border-box; box-shadow: inset 0 0 0 1px var(--trait); }
.ligne-deux { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.groupe { display: flex; flex-direction: column; gap: 8px; }
fieldset { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
legend { padding: 0; margin-bottom: 8px; }
.couleurs { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.pastille { width: 32px; height: 32px; border-radius: 50%; border: 0; padding: 0; }
.pastille[aria-pressed="true"] { box-shadow: 0 0 0 2px var(--carte), 0 0 0 4px var(--txt); }
.separateur { width: 1px; height: 24px; background: var(--trait); margin: 0 8px; }
.libre { display: inline-flex; align-items: center; gap: 8px; min-height: 36px; padding: 0 12px 0 4px; border: 1px solid var(--champ-bord); border-radius: 8px; color: var(--sec); cursor: pointer; }
.libre input { width: 28px; height: 28px; padding: 0; border: 0; background: transparent; }
.modes { display: flex; flex-wrap: wrap; gap: 8px; }
.mode { flex: 1 1 200px; display: flex; gap: 12px; align-items: flex-start; padding: 12px; border-radius: 10px; box-shadow: inset 0 0 0 1px var(--trait); line-height: 20px; color: var(--sec); }
.mode.actif { box-shadow: inset 0 0 0 1px var(--acc); background: var(--acc-doux); color: var(--txt); }
.mode input { margin-top: 3px; }
.sec { color: var(--sec); }
.mdp { letter-spacing: 0.12em; }
.erreur { margin: 0; padding: 12px; border-radius: 10px; background: var(--erreur-doux); color: var(--erreur); line-height: 20px; }
.statut { margin: 0; color: var(--sec); }
.statut.ok { color: var(--ok); }
.actions { display: flex; justify-content: flex-end; gap: 8px; padding-top: 24px; border-top: 1px solid var(--trait); }
.guide { flex: 1 1 300px; min-width: 0; background: var(--carte); border-radius: 16px; padding: 24px; display: flex; flex-direction: column; gap: 16px; box-sizing: border-box; box-shadow: inset 0 0 0 1px var(--trait); }
.guide h2 { margin: 0; font-size: 15px; font-weight: 500; }
.guide ol { margin: 0; padding-left: 20px; display: flex; flex-direction: column; gap: 12px; line-height: 20px; color: var(--sec); }
.note { margin: 0; padding: 12px; border-radius: 10px; background: var(--releve); font-size: 13px; line-height: 20px; color: var(--sec); }
.chemin { font-size: 13px; color: var(--muet); }
.mode input:disabled { cursor: default; }
.ms { display: flex; flex-direction: column; gap: 12px; }
.ms p { margin: 0; line-height: 20px; }
.ms-bloc { display: flex; flex-direction: column; gap: 12px; }
.ms-page { font-size: 16px; overflow-wrap: anywhere; user-select: all; }
.ms-code { align-self: flex-start; padding: 12px 20px; border-radius: 12px; background: var(--acc-doux); box-shadow: inset 0 0 0 1px var(--acc); font-size: 32px; font-weight: 500; letter-spacing: 0.18em; line-height: 1.2; user-select: all; }
.ms-detail { font-size: 12px; overflow-wrap: anywhere; }
.ms-url { min-height: 112px; padding: 8px 12px; font-size: 12px; line-height: 18px; resize: vertical; overflow-wrap: anywhere; }
.ms-boutons { display: flex; flex-wrap: wrap; gap: 8px; }
.ms-dossiers { width: 100%; border-collapse: collapse; font-size: 13px; }
.ms-dossiers th { text-align: left; font-weight: 500; color: var(--sec); padding: 6px 8px; border-bottom: 1px solid var(--trait); }
.ms-dossiers td { padding: 6px 8px; border-bottom: 1px solid var(--trait); overflow-wrap: anywhere; }
.ms-dossiers .nombre { text-align: right; white-space: nowrap; }
.ms-dossiers tr.hors td { color: var(--muet); }
.ms-technique { font-size: 12px; color: var(--sec); }
.ms-technique summary { cursor: pointer; font-size: 13px; }
.ms-technique p, .ms-technique ul { margin: 8px 0 0; padding: 0; list-style: none; line-height: 18px; overflow-wrap: anywhere; }
/* Ecran etroit (voir ecran.js) : une colonne, cadres sans marges, boutons
   sur toute la largeur. */
:root[data-etroit] header { padding: 0 12px; }
:root[data-etroit] .retour { min-height: 44px; }
:root[data-etroit] .corps { padding: 12px; gap: 12px; }
:root[data-etroit] .formulaire { flex-basis: 100%; padding: 20px 16px; }
:root[data-etroit] .guide { flex-basis: 100%; padding: 20px 16px; }
:root[data-etroit] .ligne-deux { grid-template-columns: minmax(0, 1fr); }
:root[data-etroit] .pastille { width: 36px; height: 36px; }
:root[data-etroit] .libre { min-height: 44px; }
:root[data-etroit] .mode input { margin-top: 0; }
:root[data-etroit] .actions { flex-wrap: wrap; }
:root[data-etroit] .actions .btn, :root[data-etroit] .ms-boutons .btn { flex: 1 1 auto; }
:root[data-etroit] .ms-code { font-size: 26px; }
:root[data-etroit] .ms-dossiers { font-size: 12px; }
:root[data-etroit] .ms-dossiers th, :root[data-etroit] .ms-dossiers td { padding: 6px 4px; overflow-wrap: break-word; }
:root[data-etroit] .ms-technique summary { padding: 10px 0; }
</style>
