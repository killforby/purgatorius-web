<script setup>
// Aiguillage des ecrans (pas de routeur) :
//   aucun compte                  -> accueil
//   compte actif non synchronise  -> synchro (reprend la ou elle s'est arretee)
//   sinon                         -> compte
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { Etat, ChoisirCompte, NoterActivite } from '../wailsjs/go/app/App';
import { choisirLangue, choisirSysteme, langueSysteme, t } from './i18n.js';
import { chargerReglages } from './reglages.js';
import { lienPerdu, modeWeb } from './web.js';
import { declarerRetour } from './retour.js';
import { compteRebut, vueGmail } from './vueGmail.js';
import Administration from './composants/Administration.vue';
import Accueil from './ecrans/Accueil.vue';
import Profil from './ecrans/Profil.vue';
import Synchro from './ecrans/Synchro.vue';
import Carte from './ecrans/Carte.vue';

const etat = ref(null);
const ecran = ref('chargement');
// Version web, ecran d'accueil (aucune boite encore) : l'administration reste
// joignable (se deconnecter, changer son mot de passe, gerer les personnes).
// Ailleurs, c'est la carte qui l'ouvre.
const administration = ref(false);
const compteActif = computed(() => etat.value?.comptes.find((c) => c.id === etat.value.actif) || null);
// Le compte que la carte montre : le compte actif, ou sa vue « spam et
// corbeille » quand elle est ouverte (compte Gmail, voir vueGmail.js). Un
// autre compte choisi, la vue se referme.
const compteCarte = computed(() => {
  const c = compteActif.value;
  return c && vueGmail.role && c.fournisseur === 'gmail' ? compteRebut(c) : c;
});
watch(() => etat.value?.actif, () => { vueGmail.role = ''; vueGmail.libelleSuivant = ''; });

async function recharger() {
  etat.value = await Etat();
  choisirSysteme(etat.value.systeme);
  if (!etat.value.langue) choisirLangue(langueSysteme());
  else choisirLangue(etat.value.langue);
  // Theme, mode daltonien et autres reglages de l'ecran Administration.
  chargerReglages(etat.value.reglages);
}

function aiguiller() {
  if (!etat.value.comptes.length) ecran.value = 'accueil';
  else if (!compteActif.value?.synchroComplete) ecran.value = 'synchro';
  else ecran.value = 'compte';
}

// La synchro automatique attend que la personne ait fini de se servir de
// l'ecran : on signale son activite, au plus deux fois par minute.
let dernierSignal = 0;
function signalerActivite() {
  const maintenant = Date.now();
  if (maintenant - dernierSignal < 30000) return;
  dernierSignal = maintenant;
  NoterActivite().catch(() => {});
}
const gestes = ['pointerdown', 'keydown', 'wheel'];

onMounted(async () => {
  gestes.forEach((g) => window.addEventListener(g, signalerActivite, { capture: true, passive: true }));
  await recharger();
  aiguiller();
});
onUnmounted(() => gestes.forEach((g) => window.removeEventListener(g, signalerActivite, { capture: true })));

// Ecran d'ajout d'un compte. reconnexion : le compte Outlook dont l'acces a
// expire, pour ouvrir l'ecran deja rempli (voir Profil.vue) ; null pour un
// ajout ordinaire.
const reconnexion = ref(null);
function ajouter() {
  reconnexion.value = null;
  ecran.value = 'profil';
}
function reconnecter() {
  const c = compteActif.value;
  reconnexion.value = c ? { nom: c.nom, adresse: c.adresse, couleur: c.couleur } : null;
  ecran.value = 'profil';
}

async function apresCreation() {
  reconnexion.value = null;
  await recharger();
  ecran.value = 'synchro';
}

async function apresSynchro() {
  await recharger();
  ecran.value = 'compte';
}

async function choisir(id) {
  await ChoisirCompte(id);
  await recharger();
  aiguiller();
}

// Apres renommage, changement de couleur ou suppression d'un compte.
async function actualiser() {
  await recharger();
  aiguiller();
}

function annulerProfil() {
  reconnexion.value = null;
  if (etat.value.comptes.length) aiguiller();
  else ecran.value = 'accueil';
}

// Bouton Retour du telephone (version web sur ecran etroit, voir retour.js)
// pour les ecrans qui ne sont pas la carte : ajout d'un compte, nouvelle
// synchro d'un compte deja synchronise, administration ouverte de l'accueil.
// La carte declare la sienne.
const synchroQuittable = computed(() => ecran.value === 'synchro' && !!compteActif.value?.synchroComplete);
declarerRetour(
  () => (administration.value ? 1 : 0) + (ecran.value === 'profil' || synchroQuittable.value ? 1 : 0),
  () => {
    if (administration.value) document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
    else if (ecran.value === 'profil') annulerProfil();
    else if (synchroQuittable.value) ecran.value = 'compte';
  },
);
</script>

<template>
  <p v-if="ecran === 'chargement'" class="chargement">{{ t('commun.chargement') }}</p>
  <p v-else-if="etat?.erreur" class="erreur-globale" role="alert">{{ t('erreur.registre', { detail: etat.erreur }) }}</p>
  <template v-else-if="ecran === 'accueil'">
    <Accueil @ajouter="ajouter" />
    <button v-if="modeWeb" type="button" class="admin-accueil" aria-haspopup="dialog" :aria-label="t('admin.titre')" :title="t('admin.titre')" @click="administration = true">
      <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3" /><path d="M19.4 15a1.7 1.7 0 0 0 .34 1.87l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.7 1.7 0 0 0-1.87-.34 1.7 1.7 0 0 0-1.03 1.56V21a2 2 0 1 1-4 0v-.09a1.7 1.7 0 0 0-1.11-1.56 1.7 1.7 0 0 0-1.87.34l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.7 1.7 0 0 0 .34-1.87 1.7 1.7 0 0 0-1.56-1.03H3a2 2 0 1 1 0-4h.09a1.7 1.7 0 0 0 1.56-1.11 1.7 1.7 0 0 0-.34-1.87l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.7 1.7 0 0 0 1.87.34h.01a1.7 1.7 0 0 0 1.03-1.56V3a2 2 0 1 1 4 0v.09a1.7 1.7 0 0 0 1.03 1.56 1.7 1.7 0 0 0 1.87-.34l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.7 1.7 0 0 0-.34 1.87v.01a1.7 1.7 0 0 0 1.56 1.03H21a2 2 0 1 1 0 4h-.09a1.7 1.7 0 0 0-1.51 1.03z" /></svg>
    </button>
    <Administration v-if="administration" :synchro-auto="etat.synchroAuto" onglet="reglages" @fermer="administration = false" @change="actualiser" />
  </template>
  <Profil v-else-if="ecran === 'profil'" :reconnexion="reconnexion" @cree="apresCreation" @annuler="annulerProfil" />
  <Synchro v-else-if="ecran === 'synchro' && compteActif" :key="compteActif.id" :compte="compteActif" :etat="etat" @terminee="apresSynchro"
    @retour="ecran = 'compte'" @choisir="choisir" @recharger="recharger" @supprime="actualiser" @ajouter="ajouter" @reconnecter="reconnecter" />
  <Carte v-else-if="ecran === 'compte' && compteActif" :etat="etat" :compte="compteCarte"
    @choisir="choisir" @ajouter="ajouter" @reconnecter="reconnecter" @synchroniser="ecran = 'synchro'" @recharger="actualiser" />
  <!-- Version web : le serveur ne repond plus (le lien se retablit seul). -->
  <p v-if="lienPerdu" class="lien-perdu" role="status">{{ t('web.lienPerdu') }}</p>
</template>

<style scoped>
.chargement, .erreur-globale { padding: 32px; color: var(--sec); }
.erreur-globale { color: var(--erreur); }
.admin-accueil {
  position: fixed; top: 8px; right: 10px; z-index: 6; display: inline-flex; align-items: center; justify-content: center;
  width: 30px; height: 30px; padding: 0; border: 0; border-radius: 8px; background: transparent; color: var(--sec); cursor: pointer;
}
.admin-accueil:hover { background: var(--releve); color: var(--txt); }
:root[data-etroit] .admin-accueil { top: 10px; right: 8px; width: 40px; height: 40px; }
.lien-perdu {
  position: fixed; left: 50%; bottom: 16px; transform: translateX(-50%); z-index: 1000; max-width: calc(100vw - 32px);
  padding: 10px 16px; border-radius: 10px; background: var(--txt); color: var(--bg); font-size: 13px; box-shadow: 0 6px 20px rgba(0, 0, 0, 0.25);
}
</style>
