<script setup>
// Connexion d'une boite IMAP generique (Orange, Free, Infomaniak ou un autre
// serveur), dans l'ecran d'ajout de compte. Deux temps : le controle de la
// boite (lecture seule, rien n'est enregistre), dont le resultat est montre
// en entier, puis l'enregistrement du compte. Entre les deux la saisie est
// figee : ce qui est enregistre est ce qui a ete controle.
//
// Le mot de passe est celui de la boite. Il reste dans ce composant jusqu'a
// l'enregistrement, n'est envoye qu'a l'application (qui ne le transmet qu'au
// serveur choisi) et n'est jamais affiche ni journalise.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { AjouterCompte, PrereglagesIMAP, TesterConnexionIMAP } from '../../wailsjs/go/app/App';
import { t } from '../i18n.js';
import { fmtNombre } from '../format.js';
import { texteErreurSynchro } from '../erreurs.js';

const props = defineProps({
  nom: { type: String, default: '' },
  adresse: { type: String, default: '' },
  couleur: { type: String, default: '#60A5FA' },
  adresseValide: { type: Boolean, default: false },
});
// occupe : la saisie de l'ecran (adresse, messagerie) doit etre figee.
const emit = defineEmits(['cree', 'annuler', 'occupe']);

const prereglages = ref([]); // [{ cle, nom, hote, port, domaines }]
const choix = ref(''); // cle d'un prereglage, ou 'autre' ; '' tant que rien n'est choisi
const choisiALaMain = ref(false);
const hote = ref('');
const port = ref(993);
const identifiant = ref('');
const identifiantSaisi = ref(false);
const mdp = ref('');
const etape = ref('saisie'); // saisie | controle | bilan | ajout
const erreur = ref('');
const bilan = ref(null);
let tentative = 0; // une reponse arrivee apres un abandon est ignoree

const fige = computed(() => etape.value !== 'saisie');
watch(fige, (v) => emit('occupe', v));

const domaine = computed(() => props.adresse.trim().toLowerCase().split('@')[1] || '');
function prereglageDe(cle) { return prereglages.value.find((p) => p.cle === cle) || null; }

function appliquer(cle) {
  choix.value = cle;
  const p = prereglageDe(cle);
  if (p) { hote.value = p.hote; port.value = p.port; }
}
function choisir(cle) {
  if (fige.value) return;
  choisiALaMain.value = true;
  erreur.value = '';
  if (cle === 'autre' && prereglageDe(choix.value)) { hote.value = ''; port.value = 993; }
  appliquer(cle);
}
// Tant que la personne n'a rien choisi elle-meme, le fournisseur suit le
// domaine de l'adresse saisie.
watch([domaine, prereglages], () => {
  if (choisiALaMain.value || fige.value) return;
  const p = prereglages.value.find((x) => x.domaines.includes(domaine.value));
  if (p) appliquer(p.cle);
});
// L'identifiant est l'adresse, sauf si la personne en a saisi un autre.
watch(() => props.adresse, (a) => { if (!identifiantSaisi.value) identifiant.value = a.trim(); }, { immediate: true });

onMounted(async () => {
  try { prereglages.value = (await PrereglagesIMAP()) || []; } catch (_) { prereglages.value = []; }
});
onBeforeUnmount(() => { tentative += 1; mdp.value = ''; });

// Le serveur ne se saisit que pour « Autre serveur ».
const serveurFige = computed(() => fige.value || choix.value !== 'autre');
const portValide = computed(() => Number.isInteger(Number(port.value)) && Number(port.value) >= 1 && Number(port.value) <= 65535);
const pret = computed(() => props.adresseValide && !!choix.value && hote.value.trim() !== '' && portValide.value && mdp.value !== '' && etape.value === 'saisie');
const dossiersCarte = computed(() => (bilan.value?.dossiers || []).filter((d) => d.compte).length);
const devines = computed(() => (bilan.value?.dossiers || []).some((d) => d.devine));

function saisie() {
  return { adresse: props.adresse, identifiant: identifiant.value, motDePasse: mdp.value, hote: hote.value, port: Number(port.value) || 0 };
}
function texteErreur(r) {
  return texteErreurSynchro({ fournisseur: 'imap', hote: r.hote || hote.value.trim() }, r.code, r.detail);
}

async function controler() {
  if (!pret.value) return;
  const moi = ++tentative;
  erreur.value = '';
  bilan.value = null;
  etape.value = 'controle';
  let r;
  try { r = await TesterConnexionIMAP(saisie()); } catch (e) { r = { ok: false, code: 'autre', detail: String(e) }; }
  if (moi !== tentative) return;
  if (!r.ok) { etape.value = 'saisie'; erreur.value = texteErreur(r); return; }
  bilan.value = r;
  etape.value = 'bilan';
}

async function enregistrer() {
  const b = bilan.value;
  if (!b || etape.value !== 'bilan') return;
  erreur.value = '';
  etape.value = 'ajout';
  try {
    await AjouterCompte({ nom: props.nom, adresse: props.adresse, couleur: props.couleur, fournisseur: 'imap',
      motDePasse: mdp.value, hote: b.hote, port: b.port, identifiant: identifiant.value });
    tentative += 1;
    mdp.value = '';
    emit('cree');
  } catch (e) {
    etape.value = 'bilan';
    erreur.value = t('erreur.ms_enregistrement', { detail: String(e) });
  }
}

function recommencer() {
  tentative += 1;
  erreur.value = '';
  bilan.value = null;
  etape.value = 'saisie';
}

function origine(d) {
  if (!d.role || d.role === 'reception') return '';
  return t(d.devine ? 'imap.roleDevine' : 'imap.roleDesigne');
}
</script>

<template>
  <section class="imap" aria-live="polite">
    <fieldset>
      <legend class="etiquette">{{ t('imap.fournisseur') }}</legend>
      <div class="segments" role="radiogroup" :aria-label="t('imap.fournisseur')">
        <button v-for="p in prereglages" :key="p.cle" type="button" role="radio" :aria-checked="choix === p.cle" :disabled="fige" @click="choisir(p.cle)">{{ p.nom }}</button>
        <button type="button" role="radio" :aria-checked="choix === 'autre'" :disabled="fige" @click="choisir('autre')">{{ t('imap.autreServeur') }}</button>
      </div>
    </fieldset>
    <div class="ligne-serveur">
      <label class="groupe"><span class="etiquette">{{ t('imap.serveur') }}</span>
        <input v-model="hote" class="champ mono" type="text" placeholder="imap.exemple.fr" autocomplete="off" spellcheck="false" :readonly="serveurFige" />
      </label>
      <label class="groupe port"><span class="etiquette">{{ t('imap.port') }}</span>
        <input v-model="port" class="champ mono" type="number" min="1" max="65535" :readonly="serveurFige" />
      </label>
    </div>
    <span class="aide">{{ t('imap.serveurAide') }}</span>
    <label class="groupe"><span class="etiquette">{{ t('imap.identifiant') }}</span>
      <input v-model="identifiant" class="champ" type="text" autocomplete="off" spellcheck="false" :readonly="fige" @input="identifiantSaisi = true" />
      <span class="aide">{{ t('imap.identifiantAide') }}</span>
    </label>
    <label class="groupe"><span class="etiquette">{{ t('imap.mdp') }}</span>
      <input v-model="mdp" class="champ mono" type="password" autocomplete="new-password" data-1p-ignore data-lpignore="true" data-bwignore="true" data-form-type="other" spellcheck="false" :readonly="fige" @keydown.enter.prevent="controler" />
      <span class="aide">{{ t('imap.mdpAide', { serveur: hote.trim() || t('imap.leServeur') }) }}</span>
    </label>

    <p v-if="etape === 'controle'" class="statut" role="status">{{ t('imap.controle', { serveur: hote.trim() }) }}</p>

    <div v-if="bilan" class="bloc">
      <p class="statut ok" role="status">{{ t('ms.bilan', { n: fmtNombre(bilan.messages), d: dossiersCarte }) }}</p>
      <table class="dossiers">
        <thead><tr><th>{{ t('ms.colDossier') }}</th><th>{{ t('ms.colRole') }}</th><th class="nombre">{{ t('ms.colMessages') }}</th></tr></thead>
        <tbody>
          <tr v-for="d in bilan.dossiers" :key="d.nom" :class="{ hors: !d.compte }">
            <td>{{ d.nom }}</td>
            <td>{{ t('ms.role.' + (d.role || 'autre')) }}<span v-if="origine(d)" class="origine" :class="{ devine: d.devine }"> · {{ origine(d) }}</span></td>
            <td class="mono nombre">{{ d.messages < 0 ? t('ms.nonCompte') : fmtNombre(d.messages) }}</td>
          </tr>
        </tbody>
      </table>
      <dl class="capacites">
        <div><dt>{{ t('imap.sait.deplacement') }}</dt><dd>{{ t(bilan.deplacement ? 'ms.oui' : 'ms.non') }}</dd></div>
        <div><dt>{{ t('imap.sait.suppression') }}</dt><dd>{{ t(bilan.suppressionCiblee ? 'ms.oui' : 'ms.non') }}</dd></div>
        <div><dt>{{ t('imap.sait.corbeille') }}</dt><dd>{{ t(bilan.corbeilleDesignee ? 'ms.oui' : 'ms.non') }}</dd></div>
        <div><dt>{{ t('imap.sait.indesirables') }}</dt><dd>{{ t(bilan.indesirablesDesignes ? 'ms.oui' : 'ms.non') }}</dd></div>
      </dl>
      <details class="technique" open>
        <summary>{{ t('ms.technique') }}</summary>
        <p class="mono">{{ bilan.hote }}:{{ bilan.port }} · {{ bilan.accueil || '∅' }}</p>
        <p class="mono">{{ (bilan.capacites || []).join(' ') }}</p>
        <ul class="mono"><li v-for="d in bilan.dossiers" :key="d.nom">{{ d.nom }} : {{ (d.attributs || []).join(' ') || '∅' }}</li></ul>
      </details>
      <p v-if="devines" class="note">{{ t('imap.bilanDevines') }}</p>
      <p class="sec conclusion" :class="{ ouvert: bilan.ecritures }">{{ t(bilan.ecritures ? 'imap.bilanEcritures' : 'imap.bilanLectureSeule') }}</p>
    </div>

    <p v-if="erreur" class="erreur" role="alert">{{ erreur }}</p>
    <div class="actions">
      <button v-if="etape === 'saisie' || etape === 'controle'" type="button" class="btn btn-secondaire" @click="emit('annuler')">{{ t('commun.annuler') }}</button>
      <button v-else type="button" class="btn btn-secondaire" :disabled="etape === 'ajout'" @click="recommencer">{{ t('ms.recommencer') }}</button>
      <button v-if="etape === 'saisie' || etape === 'controle'" type="button" class="btn btn-principal" :disabled="!pret" @click="controler">{{ t('imap.controler') }}</button>
      <button v-else type="button" class="btn btn-principal" :disabled="etape === 'ajout'" @click="enregistrer">{{ t('ms.enregistrer') }}</button>
    </div>
  </section>
</template>

<style scoped>
.imap { display: flex; flex-direction: column; gap: 16px; }
fieldset { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
legend { padding: 0; margin-bottom: 8px; }
.groupe { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
.segments { display: inline-flex; flex-wrap: wrap; align-self: flex-start; padding: 3px; gap: 2px; border-radius: 10px; background: var(--releve); }
.segments button { min-height: 32px; padding: 0 14px; border: 0; border-radius: 8px; background: transparent; color: var(--sec); font-size: 14px; cursor: pointer; }
.segments button[aria-checked="true"] { background: var(--carte); color: var(--txt); box-shadow: 0 0 0 1px var(--trait); }
.segments button:disabled { cursor: default; }
.ligne-serveur { display: grid; grid-template-columns: minmax(0, 1fr) 112px; gap: 16px; }
.champ[readonly] { color: var(--sec); }
.sec { margin: 0; color: var(--sec); line-height: 20px; }
.conclusion.ouvert { color: var(--txt); }
.statut { margin: 0; color: var(--sec); }
.statut.ok { color: var(--ok); }
.erreur { margin: 0; padding: 12px; border-radius: 10px; background: var(--erreur-doux); color: var(--erreur); line-height: 20px; }
.note { margin: 0; padding: 12px; border-radius: 10px; background: var(--releve); font-size: 13px; line-height: 20px; color: var(--sec); }
.bloc { display: flex; flex-direction: column; gap: 12px; }
.dossiers { width: 100%; border-collapse: collapse; font-size: 13px; }
.dossiers th { text-align: left; font-weight: 500; color: var(--sec); padding: 6px 8px; border-bottom: 1px solid var(--trait); }
.dossiers td { padding: 6px 8px; border-bottom: 1px solid var(--trait); overflow-wrap: anywhere; }
.dossiers .nombre { text-align: right; white-space: nowrap; }
.dossiers tr.hors td { color: var(--muet); }
.origine { color: var(--muet); }
.origine.devine { color: var(--sec); font-style: italic; }
.capacites { margin: 0; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 4px 16px; font-size: 13px; }
.capacites div { display: flex; justify-content: space-between; gap: 8px; padding: 4px 0; border-bottom: 1px solid var(--trait); }
.capacites dt { color: var(--sec); }
.capacites dd { margin: 0; font-weight: 500; }
.technique { font-size: 12px; color: var(--sec); }
.technique summary { cursor: pointer; font-size: 13px; }
.technique p, .technique ul { margin: 8px 0 0; padding: 0; list-style: none; line-height: 18px; overflow-wrap: anywhere; }
.actions { display: flex; justify-content: flex-end; gap: 8px; padding-top: 24px; border-top: 1px solid var(--trait); }
/* Ecran etroit (voir ecran.js). */
:root[data-etroit] .segments button { min-height: 40px; }
:root[data-etroit] .ligne-serveur { grid-template-columns: minmax(0, 1fr) 96px; gap: 8px; }
:root[data-etroit] .capacites { grid-template-columns: minmax(0, 1fr); }
:root[data-etroit] .dossiers { font-size: 12px; }
:root[data-etroit] .dossiers th, :root[data-etroit] .dossiers td { padding: 6px 4px; overflow-wrap: break-word; }
:root[data-etroit] .actions { flex-wrap: wrap; }
:root[data-etroit] .actions .btn { flex: 1 1 auto; }
:root[data-etroit] .technique summary { padding: 10px 0; }
</style>
