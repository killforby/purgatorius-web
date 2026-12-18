<script setup>
// Administration, onglet Utilisateurs (version web, administrateur seulement) :
// les personnes qui ont leur propre espace sur ce serveur. Chacune a ses
// boites mail, son historique et ses reglages, que l'administrateur ne voit
// pas ici. Il cree les personnes, leur redonne un mot de passe provisoire,
// les desactive ou les retire.
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { t } from '../i18n.js';
import { fmtDate } from '../format.js';
import { qui, serveur, texteRefus } from '../web.js';

const personnes = ref([]);
const max = ref(0);
const charge = ref(false);
const occupe = ref(false);
const echec = ref('');
const message = ref('');
// Creation.
const identifiant = ref('');
const provisoire = ref('');
// Action en cours de saisie sur une personne : { id, quoi: 'motdepasse' | 'supprimer' }.
const ouverte = ref(null);
const saisie = ref('');

const presentes = computed(() => personnes.value.filter((p) => !p.suppression).length);
const complet = computed(() => max.value > 0 && presentes.value >= max.value);

async function lister() {
  const rep = await serveur.personnes();
  charge.value = true;
  if (!rep.ok) { echec.value = texteRefus(rep); return; }
  personnes.value = rep.utilisateurs || [];
  max.value = rep.max || 0;
}

// faire : une demande au serveur, puis la liste a jour.
async function faire(demande, reussite) {
  if (occupe.value) return false;
  occupe.value = true;
  echec.value = '';
  message.value = '';
  const rep = await demande();
  if (rep.ok) message.value = reussite;
  else echec.value = texteRefus(rep);
  // Meme refusee, la demande a pu changer quelque chose (personne retiree
  // dont les donnees restent a effacer).
  await lister();
  occupe.value = false;
  return rep.ok;
}

async function creer() {
  const nom = identifiant.value.trim();
  if (await faire(() => serveur.creer(nom, provisoire.value), t('util.cree', { nom }))) {
    identifiant.value = '';
    provisoire.value = '';
  }
}

function ouvrir(p, quoi) {
  ouverte.value = { id: p.id, quoi };
  saisie.value = '';
  echec.value = '';
  message.value = '';
}

// L'etat des personnes change sans l'administrateur (premiere connexion, mot
// de passe choisi) : la liste se relit d'elle-meme tant que l'onglet est
// ouvert, hors d'une demande en cours.
let releve = 0;
function relire() { if (!occupe.value) lister(); }
function refermer() { ouverte.value = null; saisie.value = ''; }
const estOuverte = (p, quoi) => ouverte.value && ouverte.value.id === p.id && ouverte.value.quoi === quoi;

async function redonner(p) {
  if (await faire(() => serveur.redonnerMotDePasse(p.id, saisie.value), t('util.redonne', { nom: p.identifiant }))) refermer();
}
async function basculer(p) {
  await faire(() => serveur.activer(p.id, !p.actif), t(p.actif ? 'util.desactivee' : 'util.reactivee', { nom: p.identifiant }));
}
async function supprimer(p) {
  if (await faire(() => serveur.supprimer(p.id, saisie.value), t('util.supprimee', { nom: p.identifiant }))) refermer();
}

function etat(p) {
  if (p.suppression) return t('util.etat.suppression');
  if (!p.actif) return t('util.etat.desactivee');
  if (p.provisoire) return t('util.etat.provisoire');
  return p.connexion ? t('util.etat.connexion', { date: fmtDate(p.connexion * 1000) }) : t('util.etat.jamais');
}

onMounted(() => { lister(); releve = setInterval(relire, 15000); });
onBeforeUnmount(() => clearInterval(releve));
</script>

<template>
  <div class="contenu">
    <p v-if="echec" class="erreur" role="alert">{{ echec }}</p>
    <p v-else-if="message" class="aide fait" role="status">{{ message }}</p>

    <section class="groupe" aria-labelledby="util-liste">
      <h3 id="util-liste">{{ t('util.titre') }}</h3>
      <p class="aide">{{ t('util.aide') }}</p>
      <ul class="personnes">
        <li>
          <div class="ligne">
            <span class="qui"><strong>{{ qui.identifiant }}</strong><span class="etat">{{ t('util.etat.admin') }}</span></span>
          </div>
        </li>
        <li v-for="p in personnes" :key="p.id" :class="{ eteinte: !p.actif }">
          <div class="ligne">
            <span class="qui"><strong>{{ p.identifiant }}</strong><span class="etat">{{ etat(p) }}</span></span>
            <span v-if="!p.suppression" class="gestes">
              <button type="button" class="btn btn-secondaire petit" :disabled="occupe" @click="ouvrir(p, 'motdepasse')">{{ t('util.redonner') }}</button>
              <button type="button" class="btn btn-secondaire petit" :disabled="occupe" @click="basculer(p)">{{ t(p.actif ? 'util.desactiver' : 'util.reactiver') }}</button>
              <button type="button" class="btn btn-secondaire petit" :disabled="occupe" @click="ouvrir(p, 'supprimer')">{{ t('util.supprimer') }}</button>
            </span>
          </div>
          <form v-if="estOuverte(p, 'motdepasse')" class="depli" @submit.prevent="redonner(p)">
            <p class="aide">{{ t('util.redonner.aide', { nom: p.identifiant }) }}</p>
            <label class="saisie"><span>{{ t('util.provisoire') }}</span>
              <input v-model="saisie" class="champ" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" :disabled="occupe"></label>
            <span class="gestes">
              <button type="submit" class="btn btn-principal petit" :disabled="occupe || saisie.length < 8">{{ t('util.redonner.valider') }}</button>
              <button type="button" class="btn btn-secondaire petit" :disabled="occupe" @click="refermer">{{ t('actions.annuler') }}</button>
            </span>
          </form>
          <form v-if="estOuverte(p, 'supprimer')" class="depli" @submit.prevent="supprimer(p)">
            <p class="question">{{ t('util.supprimer.question', { nom: p.identifiant }) }}</p>
            <p class="aide">{{ t('util.supprimer.aide') }}</p>
            <label class="saisie"><span>{{ t('util.supprimer.retaper', { nom: p.identifiant }) }}</span>
              <input v-model="saisie" class="champ" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" :disabled="occupe"></label>
            <span class="gestes">
              <button type="submit" class="btn danger petit" :disabled="occupe || saisie !== p.identifiant">{{ t('util.supprimer.valider') }}</button>
              <button type="button" class="btn btn-secondaire petit" :disabled="occupe" @click="refermer">{{ t('actions.annuler') }}</button>
            </span>
          </form>
        </li>
      </ul>
      <p v-if="charge" class="aide">{{ t('util.compte', { n: presentes, max }) }}</p>
    </section>

    <section class="groupe" aria-labelledby="util-creer">
      <h3 id="util-creer">{{ t('util.creer') }}</h3>
      <p v-if="complet" class="aide">{{ t('util.complet', { max }) }}</p>
      <form v-else class="depli" @submit.prevent="creer">
        <label class="saisie"><span>{{ t('util.identifiant') }}</span>
          <input v-model="identifiant" class="champ" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="64" :disabled="occupe"></label>
        <p class="aide">{{ t('util.identifiant.aide') }}</p>
        <label class="saisie"><span>{{ t('util.provisoire') }}</span>
          <input v-model="provisoire" class="champ" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" :disabled="occupe"></label>
        <p class="aide">{{ t('util.provisoire.aide') }}</p>
        <span class="gestes">
          <button type="submit" class="btn btn-principal petit" :disabled="occupe || !identifiant.trim() || provisoire.length < 8">{{ t('util.creer.valider') }}</button>
        </span>
      </form>
    </section>

    <section class="groupe" aria-labelledby="util-savoir">
      <h3 id="util-savoir">{{ t('util.savoir') }}</h3>
      <p class="aide">{{ t('util.savoir.disque') }}</p>
      <p class="aide">{{ t('util.savoir.admin') }}</p>
    </section>
  </div>
</template>

<style scoped>
h3 { margin: 0; font-size: 14px; font-weight: 500; }
p { margin: 0; }
.contenu { flex: 1 1 auto; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 12px; padding-right: 4px; }
.aide { font-size: 13px; line-height: 19px; color: var(--sec); }
.fait { color: var(--txt); }
.erreur { font-size: 13px; line-height: 19px; color: var(--erreur); }
.question { font-size: 14px; line-height: 20px; }
.groupe { flex: 0 0 auto; display: flex; flex-direction: column; gap: 8px; padding: 14px 0; border-bottom: 1px solid var(--trait); }
.groupe:first-of-type { padding-top: 0; }
.groupe:last-child { border-bottom: 0; }
.personnes { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
.personnes li { display: flex; flex-direction: column; gap: 10px; padding: 10px 0; border-bottom: 1px solid var(--trait); }
.personnes li:last-child { border-bottom: 0; }
.ligne { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.qui { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
.qui strong { font-weight: 500; overflow-wrap: anywhere; }
.etat { font-size: 12px; color: var(--sec); }
.eteinte .qui strong { color: var(--sec); }
.gestes { display: inline-flex; gap: 8px; flex-wrap: wrap; }
.petit { min-height: 32px; padding: 0 12px; font-size: 13px; }
.danger { background: var(--erreur); color: #fff; }
.depli { display: flex; flex-direction: column; gap: 8px; max-width: 420px; }
.saisie { display: flex; flex-direction: column; gap: 4px; font-size: 13px; color: var(--sec); }
</style>
