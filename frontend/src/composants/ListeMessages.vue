<script setup>
// Liste des messages du dernier niveau (lignes sur deux niveaux).
//
// Defilement virtualise, a la maniere de UITableView : lignes de hauteur fixe,
// un jeu constant d'elements DOM (cle = rang modulo la taille du jeu) que l'on
// repositionne et remplit a nouveau en defilant. L'index (UID et taille de
// chaque message, dans l'ordre) arrive d'un coup ; le contenu des lignes est
// demande par pages, a l'approche de la zone visible.
//
// Mode purgatoire (revue du Purgatoire) : les messages du Purgatoire ; un clic
// sur une ligne la selectionne (le panneau de droite montre le bilan, pas un
// message) et l'action d'une ligne ou de la selection les en retire.
import { computed, onMounted, onUnmounted, ref, shallowRef, triggerRef, watch } from 'vue';
import { IndexListe, LignesListe } from '../../wailsjs/go/app/App';
import { t } from '../i18n.js';
import { fmtJour, fmtNombre, fmtTaille } from '../format.js';
import { libelleDossier, roleDossier } from '../axes.js';
import { TYPE_GLISSE } from '../glisser.js';
import { etroit } from '../ecran.js';
import IconePurgatoire from './IconePurgatoire.vue';
import IconeRetirer from './IconeRetirer.vue';

const props = defineProps({
  compteId: { type: String, required: true },
  chemin: { type: Array, required: true }, // filtres { axe, valeur, exclure }
  boite: { type: String, default: '' },
  lecture: { type: String, default: '' },
  recherche: { type: String, default: '' }, // recherche par mots (filtre de la carte)
  texte: { type: Boolean, default: false }, // messages trouves dans le texte des mails reunis
  libelle: { type: String, default: '' }, // filtre par libelle de la carte (boite Gmail) ; sans effet sur la revue
  choisi: { type: Number, default: 0 }, // UID du message affiche dans le detail
  version: { type: Number, default: 0 }, // change quand le Purgatoire change : liste relue
  envoi: { type: Object, default: null }, // dernier envoi au Purgatoire (ou retrait, en revue) { nombre, taille }, annulable
  purgatoire: { type: Boolean, default: false }, // revue du Purgatoire
  fournisseur: { type: String, default: 'gmail' },
  // Rien ne part au Purgatoire depuis cette liste (spam et corbeille d'un
  // compte Gmail, en lecture seule) : pas de bouton d'envoi, pas de glisser.
  sansEnvoi: { type: Boolean, default: false },
  // Ecran etroit : actions du menu offertes d'un appui dans la barre du bas
  // quand des lignes sont cochees [{ cle, libelle }] (voir Carte.vue).
  raccourcis: { type: Array, default: () => [] },
});

// Etiquettes d'une ligne : les libelles de l'utilisateur chez Gmail ; pour une
// boite Outlook, le dossier du message, sauf la boite de reception (le cas
// courant, qui n'apprend rien).
function etiquettes(l) {
  if (props.fournisseur === 'gmail') return l.libelles.slice(0, 3);
  return l.libelles.filter((n) => roleDossier(n) !== 'reception').slice(0, 3).map(libelleDossier);
}
// actions : menu des actions demande pour des messages { uids, x, y, ligne }
// (ligne : la ligne du clic droit, absente pour le bouton de la selection).
// action : une action du menu demandee sans passer par lui (cle, uids).
const emit = defineEmits(['choisir', 'envoyer', 'retirer', 'annuler', 'actions', 'action']);

// Menu des actions : pour toute boite, jamais en revue du Purgatoire. Ses
// entrees dependent de la boite (voir Carte.vue : rien qui ecrive dans une
// boite en lecture seule, ni par dossier dans une boite Gmail).
const avecActions = computed(() => !props.purgatoire);

// Menu des actions d'une ligne : il porte sur toute la selection si la ligne
// en fait partie, sinon sur cette seule ligne.
function ouvrirMenuLigne(v, x, y) {
  const uids = coches.value.has(v.uid) ? [...coches.value] : [v.uid];
  emit('actions', { uids, x, y, ligne: uids.length === 1 ? v.l : null });
}
// Clic droit sur une ligne.
function menuLigne(v, ev) {
  if (!avecActions.value || !v.l) return;
  ev.preventDefault();
  // Clic droit envoye par le telephone pendant un appui long (voir plus bas) :
  // la minuterie n'a plus a ouvrir le menu.
  if (appui) { clearTimeout(appui.minuterie); appui.long = true; }
  ouvrirMenuLigne(v, ev.clientX, ev.clientY);
}
// Ecran etroit : le bouton « ... » d'une ligne ouvre le meme menu.
function menuBouton(v, ev) {
  if (!avecActions.value || !v.l) return;
  const r = ev.currentTarget.getBoundingClientRect();
  ouvrirMenuLigne(v, r.left, r.bottom + 4);
}

// Appui long sur une ligne (ecran etroit) : le menu des actions, comme le clic
// droit. Android traduit de lui-meme l'appui long en clic droit ; la minuterie
// couvre les navigateurs qui ne le font pas. Un doigt qui glisse (defilement)
// annule l'appui.
const APPUI_LONG = 500; // ms
const JEU_APPUI = 10; // px
let appui = null; // { x, y, minuterie, long }
function oublierAppui() {
  if (appui) clearTimeout(appui.minuterie);
  appui = null;
}
function debutAppui(v, ev) {
  oublierAppui();
  if (!etroit.value || !avecActions.value || !v.l || ev.touches.length !== 1) return;
  const a = { x: ev.touches[0].clientX, y: ev.touches[0].clientY, long: false, minuterie: 0 };
  a.minuterie = setTimeout(() => {
    if (appui !== a) return;
    a.long = true;
    ouvrirMenuLigne(v, a.x, a.y);
  }, APPUI_LONG);
  appui = a;
}
function suiteAppui(ev) {
  if (!appui) return;
  // Menu ouvert, doigt encore pose : la liste ne defile pas dessous.
  if (appui.long) { if (ev.cancelable) ev.preventDefault(); return; }
  const p = ev.touches[0];
  if (!p || Math.hypot(p.clientX - appui.x, p.clientY - appui.y) > JEU_APPUI) oublierAppui();
}
function finAppui() {
  const long = !!appui?.long;
  oublierAppui();
  if (!long) return;
  // Le doigt se leve apres un appui long : selon le navigateur, un clic peut
  // suivre, la ou le menu vient de s'ouvrir. Il ne doit rien declencher.
  const avaler = (ev) => { ev.stopPropagation(); ev.preventDefault(); };
  window.addEventListener('click', avaler, { capture: true, once: true });
  setTimeout(() => window.removeEventListener('click', avaler, true), 350);
}
// Bouton « Actions » de la selection : le menu s'ouvre sous le bouton.
function menuSelection(ev) {
  const r = ev.currentTarget.getBoundingClientRect();
  emit('actions', { uids: [...coches.value], x: r.left, y: r.bottom + 4, ligne: null });
}

const HAUTEUR = 60; // px par ligne
const MARGE = 6; // lignes rendues au-dela de la zone visible, de chaque cote
const PAGE = 100; // lignes demandees par lot

const tri = ref('taille');
const desc = ref(true);
const index = shallowRef({ uids: [], tailles: [] });
const lignes = shallowRef(new Map()); // uid -> ligne chargee
const pagesDemandees = new Set();
const erreur = ref('');
const zone = ref(null);
const fantome = ref(null); // image glissee : « 12 messages »
const haut = ref(0); // scrollTop
const vue = ref(600); // hauteur visible
const coches = ref(new Set());
let ancre = -1; // dernier rang coche, pour Maj+clic
let jeton = 0;

const envoyes = computed(() => props.boite === 'envoye');
const tris = computed(() => ['taille', 'date', envoyes.value ? 'destinataire' : 'expediteur', 'pj']);
const total = computed(() => index.value.uids.length);
const tailleTotale = computed(() => index.value.tailles.reduce((s, x) => s + x, 0));
const tailleMax = computed(() => {
  let m = 1;
  for (const x of index.value.tailles) if (x > m) m = x;
  return m;
});
const tailleParUid = computed(() => {
  const m = new Map();
  index.value.uids.forEach((u, i) => m.set(u, index.value.tailles[i]));
  return m;
});

// garder : la meme liste, relue (envoi au Purgatoire) ; on reste a la meme
// hauteur au lieu de revenir en haut.
async function chargerIndex(garder = false) {
  const n = ++jeton;
  erreur.value = '';
  try {
    const r = await IndexListe(props.compteId, {
      chemin: props.purgatoire ? [] : props.chemin, boite: props.boite, lecture: props.lecture, tri: tri.value, desc: desc.value, purgatoire: props.purgatoire,
      recherche: props.purgatoire ? '' : props.recherche, texte: !props.purgatoire && props.texte, libelle: props.purgatoire ? '' : props.libelle,
    });
    if (n !== jeton) return;
    index.value = r;
    lignes.value = new Map();
    pagesDemandees.clear();
    if (!garder) {
      if (zone.value) zone.value.scrollTop = 0;
      haut.value = 0;
    }
    demanderVisibles();
  } catch (e) {
    erreur.value = String(e);
  }
}

// Pages couvrant la zone visible (marge comprise) et pas encore demandees.
function demanderVisibles() {
  const { debut, fin } = fenetre.value;
  for (let p = Math.floor(debut / PAGE); p * PAGE < fin; p++) {
    if (pagesDemandees.has(p)) continue;
    pagesDemandees.add(p);
    chargerPage(p, jeton);
  }
}

async function chargerPage(p, n) {
  const uids = index.value.uids.slice(p * PAGE, (p + 1) * PAGE);
  try {
    const r = await LignesListe(props.compteId, uids);
    if (n !== jeton) return;
    for (const l of r) lignes.value.set(l.uid, l);
    triggerRef(lignes);
  } catch (e) {
    pagesDemandees.delete(p);
    erreur.value = String(e);
  }
}

const fenetre = computed(() => {
  const debut = Math.max(0, Math.floor(haut.value / HAUTEUR) - MARGE);
  const fin = Math.min(total.value, Math.ceil((haut.value + vue.value) / HAUTEUR) + MARGE);
  return { debut, fin };
});
// Taille du jeu d'elements : constante pour une hauteur de vue donnee.
const jeu = computed(() => Math.ceil(vue.value / HAUTEUR) + 2 * MARGE + 1);

const visibles = computed(() => {
  const out = [];
  const { debut, fin } = fenetre.value;
  for (let i = debut; i < fin; i++) {
    const uid = index.value.uids[i];
    out.push({ rang: i, cle: i % jeu.value, uid, taille: index.value.tailles[i], l: lignes.value.get(uid) || null });
  }
  return out;
});

function defiler() {
  haut.value = zone.value.scrollTop;
  demanderVisibles();
}

let observateur = null;
onMounted(() => {
  observateur = new ResizeObserver(() => { if (zone.value) { vue.value = zone.value.clientHeight; demanderVisibles(); } });
  observateur.observe(zone.value);
  chargerIndex();
});
onUnmounted(() => { observateur?.disconnect(); oublierAppui(); });

// Changement de filtre : nouvelle liste, selection videe. Changement de tri :
// meme ensemble, la selection reste.
watch(() => JSON.stringify([props.compteId, props.chemin, props.boite, props.lecture, props.recherche, props.texte, props.libelle]), () => { coches.value = new Set(); ancre = -1; chargerIndex(); });
watch([tri, desc], () => { ancre = -1; chargerIndex(); });
watch(() => props.version, () => { coches.value = new Set(); ancre = -1; chargerIndex(true); });
watch(envoyes, (v) => { if (tri.value === (v ? 'expediteur' : 'destinataire')) tri.value = v ? 'destinataire' : 'expediteur'; });

function trier(cle) {
  if (tri.value === cle) desc.value = !desc.value;
  else { tri.value = cle; desc.value = cle !== 'expediteur' && cle !== 'destinataire'; }
}

// Selection
const nbSel = computed(() => coches.value.size);
const tailleSel = computed(() => { let s = 0; for (const u of coches.value) s += tailleParUid.value.get(u) || 0; return s; });
const tout = computed(() => total.value > 0 && nbSel.value === total.value);
const partiel = computed(() => nbSel.value > 0 && !tout.value);

function cocher(rang, ev) {
  const uids = index.value.uids;
  const s = new Set(coches.value);
  const val = !s.has(uids[rang]);
  if (ev.shiftKey && ancre >= 0 && ancre < uids.length) {
    for (let i = Math.min(ancre, rang); i <= Math.max(ancre, rang); i++) {
      if (val) s.add(uids[i]); else s.delete(uids[i]);
    }
  } else if (val) s.add(uids[rang]); else s.delete(uids[rang]);
  ancre = rang;
  coches.value = s;
}
function toutCocher() { coches.value = new Set(index.value.uids); }
function effacer() { coches.value = new Set(); ancre = -1; }
function basculerTout() { if (tout.value) effacer(); else toutCocher(); }

function agirSelection() { if (!props.sansEnvoi) emit(props.purgatoire ? 'retirer' : 'envoyer', [...coches.value]); }
function agirLigne(v) { if (!props.sansEnvoi) emit(props.purgatoire ? 'retirer' : 'envoyer', [v.uid]); }
const texteAnnonce = computed(() => {
  const e = props.envoi;
  if (!e) return '';
  const cle = (props.purgatoire ? 'revue.retires' : 'purgatoire.envoyes') + (e.nombre > 1 ? '' : '1');
  return t(cle, { n: fmtNombre(e.nombre), taille: fmtTaille(e.taille) });
});

// Glisser une ligne : toute la selection si la ligne en fait partie.
function glisser(v, ev) {
  const uids = coches.value.has(v.uid) ? [...coches.value] : [v.uid];
  ev.dataTransfer.setData(TYPE_GLISSE, JSON.stringify(uids));
  ev.dataTransfer.effectAllowed = 'move';
  if (uids.length > 1 && fantome.value) {
    fantome.value.textContent = t('purgatoire.glisses', { n: fmtNombre(uids.length) });
    ev.dataTransfer.setDragImage(fantome.value, 16, 16);
  }
}

function choisir(v, ev) {
  if (!v.l) return;
  if (props.purgatoire) cocher(v.rang, ev);
  else emit('choisir', v.l);
}

function personne(l) {
  if (l.boite === 'envoye') return { nom: t('liste.a', { dest: l.destinataire || '?' }), adresse: '' };
  return { nom: l.nom || l.expediteur, adresse: l.nom ? l.expediteur : '' };
}
const largeurBarre = (taille) => Math.max(4, (taille / tailleMax.value) * 100) + '%';

// Raccourci Cmd+Suppr (Ctrl hors Mac) : envoie les lignes cochees au
// Purgatoire (jamais appele en revue). Renvoie faux s'il n'y en a aucune.
function envoyerCoches() {
  if (!coches.value.size || props.sansEnvoi) return false;
  agirSelection();
  return true;
}

defineExpose({ effacer, envoyerCoches });
</script>

<template>
  <section class="liste" :aria-label="t('liste.titre')">
    <div class="cadre">
      <div class="barre" :class="{ selection: nbSel > 0 }">
        <label class="case"><input type="checkbox" :checked="tout" :indeterminate="partiel" :aria-label="t('liste.caseTout')" @change="basculerTout"></label>
        <template v-if="nbSel > 0">
          <div class="infos">
            <span class="fort">{{ t(nbSel > 1 ? 'liste.selection' : 'liste.selection1', { n: fmtNombre(nbSel) }) }}</span>
            <span class="mono sec">{{ fmtTaille(tailleSel) }}</span>
            <button v-if="!tout" type="button" class="lien" @click="toutCocher">{{ t('liste.toutSelectionner', { n: fmtNombre(total) }) }}</button>
            <button type="button" class="lien discret" @click="effacer">{{ t('liste.deselectionner') }}</button>
          </div>
          <button v-if="purgatoire && !etroit" type="button" class="btn btn-secondaire envoyer" @click="agirSelection">
            <IconeRetirer />{{ t('revue.retirer') }}
          </button>
          <span v-else-if="!purgatoire && !etroit" class="groupe">
            <button v-if="avecActions" type="button" class="btn btn-secondaire envoyer" aria-haspopup="menu" @click="menuSelection">{{ t('actions.bouton') }}</button>
            <button v-if="!sansEnvoi" type="button" class="btn btn-principal envoyer" @click="agirSelection">
              <IconePurgatoire />{{ t('purgatoire.envoyer') }}
            </button>
          </span>
        </template>
        <template v-else>
          <div class="infos">
            <span v-if="envoi" role="status" class="envoi">
              <span>{{ texteAnnonce }}</span>
              <button type="button" class="annuler" @click="emit('annuler')">{{ t('purgatoire.annuler') }}</button>
            </span>
            <span v-else class="mono sec">{{ t('carte.nbMessages', { n: fmtNombre(total) }) }} · {{ fmtTaille(tailleTotale) }}</span>
          </div>
        </template>
        <div v-if="nbSel === 0" class="tri">
          <span class="muet">{{ t('liste.trierPar') }}</span>
          <div class="segments" role="radiogroup" :aria-label="t('liste.trierPar')">
            <button v-for="c in tris" :key="c" type="button" role="radio" :aria-checked="tri === c" @click="trier(c)">
              {{ t('liste.tri.' + c) }}<span v-if="tri === c" class="mono" aria-hidden="true">{{ desc ? ' ↓' : ' ↑' }}</span>
            </button>
          </div>
        </div>
      </div>
      <p v-if="erreur" class="erreur" role="alert">{{ erreur }}</p>
      <div ref="zone" class="zone" role="list" :aria-label="t('liste.titre')" @scroll.passive="defiler">
        <p v-if="!total && !erreur" class="vide">{{ t(purgatoire ? 'revue.vide' : 'liste.vide') }}</p>
        <div class="plan" :style="{ height: total * HAUTEUR + 'px' }">
          <div v-for="v in visibles" :key="v.cle" class="ligne" role="listitem" :draggable="!!v.l && !purgatoire && !sansEnvoi && !etroit" @dragstart="glisser(v, $event)" @contextmenu="menuLigne(v, $event)"
            @touchstart.passive="debutAppui(v, $event)" @touchmove="suiteAppui" @touchend="finAppui" @touchcancel="oublierAppui" :aria-setsize="total" :aria-posinset="v.rang + 1"
            :class="{ choisie: v.uid === choisi, cochee: coches.has(v.uid) }" :style="{ transform: 'translateY(' + v.rang * HAUTEUR + 'px)' }">
            <label class="case"><input type="checkbox" :checked="coches.has(v.uid)" :aria-label="t('liste.selectionner', { objet: v.l?.objet || '' })" @click="cocher(v.rang, $event)"></label>
            <span class="point"><span v-if="v.l && !v.l.lu" aria-hidden="true" /></span>
            <button v-if="v.l" type="button" class="corps" @click="choisir(v, $event)">
              <span class="haut">
                <span class="qui" :class="{ nonlu: !v.l.lu }">{{ personne(v.l).nom }}</span>
                <span v-if="personne(v.l).adresse" class="adresse">{{ personne(v.l).adresse }}</span>
              </span>
              <span class="date">{{ fmtJour(v.l.date) }}</span>
              <span class="bas">
                <span class="objet">{{ v.l.objet || t('carte.sansObjet') }}</span>
                <span v-for="lb in etiquettes(v.l)" :key="lb" class="libelle">{{ lb }}</span>
              </span>
              <span class="poids">
                <span v-if="v.l.pj" class="pj mono">
                  <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 11.5l-8.2 8.2a5 5 0 01-7.1-7.1l8.6-8.6a3.4 3.4 0 014.8 4.8l-8.6 8.6a1.7 1.7 0 01-2.4-2.4l7.9-7.9" /></svg>{{ fmtTaille(v.l.pj) }}
                </span>
                <span class="jauge" aria-hidden="true"><span :style="{ width: largeurBarre(v.taille) }" /></span>
                <span class="mono taille">{{ fmtTaille(v.taille) }}</span>
              </span>
            </button>
            <span v-else class="corps attente" aria-hidden="true"><span /><span /></span>
            <button v-if="v.l && etroit && avecActions" type="button" class="action" aria-haspopup="menu" :aria-label="t('tel.actionsLigne', { objet: v.l.objet || t('carte.sansObjet') })" @click="menuBouton(v, $event)">
              <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="1.7" /><circle cx="12" cy="12" r="1.7" /><circle cx="19" cy="12" r="1.7" /></svg>
            </button>
            <button v-else-if="v.l && !sansEnvoi" type="button" class="action" :title="t(purgatoire ? 'revue.retirer' : 'purgatoire.envoyer')"
              :aria-label="t(purgatoire ? 'revue.retirerLigne' : 'purgatoire.envoyerLigne', { objet: v.l.objet || t('carte.sansObjet') })" @click="agirLigne(v)">
              <IconeRetirer v-if="purgatoire" :taille="18" />
              <IconePurgatoire v-else :taille="18" />
            </button>
          </div>
        </div>
      </div>
      <!-- Ecran etroit : les actions sur les lignes cochees, a portee de pouce. -->
      <div v-if="etroit && nbSel > 0" class="barre-bas" role="toolbar" :aria-label="t('actions.bouton')">
        <button v-if="purgatoire" type="button" class="fort" :aria-label="t('revue.retirer')" @click="agirSelection"><IconeRetirer :taille="20" /><span>{{ t('tel.barre.retirer') }}</span></button>
        <template v-else>
          <button v-if="!sansEnvoi" type="button" class="fort" :aria-label="t('purgatoire.envoyer')" @click="agirSelection"><IconePurgatoire :taille="20" /><span>{{ t('purgatoire.titre') }}</span></button>
          <template v-if="avecActions">
            <button v-for="r in raccourcis" :key="r.cle" type="button" aria-haspopup="dialog" @click="emit('action', r.cle, [...coches])">
              <svg v-if="r.cle === 'indesirables'" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="8.5" /><path d="M6 6l12 12" /></svg>
              <svg v-else width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 21V4M5 4h11l-2 4 2 4H5" /></svg>
              <span>{{ r.libelle }}</span>
            </button>
            <button type="button" aria-haspopup="menu" @click="menuSelection">
              <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="1.7" /><circle cx="12" cy="12" r="1.7" /><circle cx="19" cy="12" r="1.7" /></svg>
              <span>{{ t('tel.plus') }}</span>
            </button>
          </template>
        </template>
      </div>
    </div>
    <p class="aide">{{ t(purgatoire ? 'revue.aide' : sansEnvoi ? 'liste.aideLecture' : avecActions ? 'liste.aideActions' : 'liste.aide') }}</p>
    <div ref="fantome" class="fantome" aria-hidden="true" />
  </section>
</template>

<style scoped>
.liste { height: 100%; display: flex; flex-direction: column; gap: 8px; min-height: 0; }
.cadre { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; border-radius: 12px; background: var(--carte); box-shadow: inset 0 0 0 1px var(--trait); overflow: hidden; }
.barre { display: flex; align-items: center; gap: 8px 12px; min-height: 52px; padding: 8px 12px 8px 0; box-sizing: border-box; border-bottom: 1px solid var(--trait); flex-wrap: wrap; flex-shrink: 0; }
.barre .tri { margin-left: auto; }
.barre.selection { background: var(--acc-selection); }
.envoyer { display: inline-flex; align-items: center; gap: 8px; min-height: 36px; padding: 0 14px; white-space: nowrap; }
/* Les boutons de la selection passent a la ligne ensemble, cales a droite. */
.groupe { display: inline-flex; align-items: center; gap: 8px; margin-left: auto; }
.envoi { display: inline-flex; align-items: center; gap: 8px; min-width: 0; }
.envoi > span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.annuler { min-height: 32px; padding: 0 10px; border: 0; border-radius: 8px; background: transparent; color: var(--acc); font-size: 13px; font-weight: 500; box-shadow: inset 0 0 0 1px var(--trait); }
.action { flex: 0 0 36px; height: 36px; margin: 0 6px; display: flex; align-items: center; justify-content: center; border: 0; border-radius: 8px; background: transparent; color: var(--sec); padding: 0; opacity: 0; }
.ligne:hover .action, .action:focus-visible { opacity: 1; }
.action:hover { background: var(--carte); color: var(--txt); }
.ligne[draggable="true"] { cursor: grab; }
.fantome { position: fixed; top: -100px; left: 0; padding: 6px 12px; border-radius: 8px; background: var(--txt); color: var(--bg); font-size: 13px; font-weight: 500; white-space: nowrap; }
.case { flex: 0 0 40px; display: flex; justify-content: center; }
.case input { width: 16px; height: 16px; margin: 0; accent-color: var(--acc); }
.infos { flex: 1 1 auto; max-width: calc(100% - 52px); min-width: 0; display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.fort { font-weight: 500; }
.sec { color: var(--sec); font-size: 12px; }
.muet { color: var(--muet); font-size: 12px; }
.lien { border: 0; background: transparent; padding: 0 4px; min-height: 32px; font-size: 13px; color: var(--acc); }
.lien.discret { color: var(--sec); }
.tri { display: flex; align-items: center; gap: 8px; }
.segments { display: flex; gap: 2px; padding: 2px; border-radius: 8px; background: var(--releve); }
.segments button { min-height: 28px; padding: 0 8px; border: 0; border-radius: 6px; background: transparent; color: var(--sec); font-size: 12px; white-space: nowrap; }
.segments button[aria-checked="true"] { background: var(--carte); color: var(--txt); font-weight: 500; box-shadow: var(--ombre-petite); }
.zone { position: relative; flex: 1 1 auto; min-height: 0; overflow-y: auto; }
.plan { position: relative; }
.vide { margin: 0; padding: 24px; color: var(--sec); }
.ligne { position: absolute; top: 0; left: 0; right: 0; height: 60px; display: flex; align-items: center; border-bottom: 1px solid var(--trait); box-sizing: border-box; will-change: transform; }
.ligne:hover { background: var(--releve); }
.ligne.cochee, .ligne.choisie { background: var(--acc-doux); }
.point { flex: 0 0 12px; display: flex; justify-content: center; }
.point span { width: 8px; height: 8px; border-radius: 50%; background: var(--acc); }
.corps { flex: 1 1 auto; min-width: 0; height: 100%; display: grid; grid-template-columns: minmax(0, 1fr) auto; grid-template-rows: 20px 20px; column-gap: 24px; row-gap: 2px; align-content: center; padding: 0 8px; border: 0; background: transparent; color: inherit; font: inherit; text-align: left; cursor: default; }
.corps:focus-visible { outline: 2px solid var(--acc); outline-offset: -2px; }
.haut, .bas { display: flex; align-items: baseline; gap: 8px; min-width: 0; overflow: hidden; white-space: nowrap; }
.bas { align-items: center; }
.qui { flex-shrink: 0; max-width: 60%; overflow: hidden; text-overflow: ellipsis; }
.qui.nonlu { font-weight: 600; }
.adresse { font-size: 12px; color: var(--muet); overflow: hidden; text-overflow: ellipsis; }
.date { font-size: 12px; color: var(--sec); text-align: right; white-space: nowrap; }
.objet { overflow: hidden; text-overflow: ellipsis; color: var(--sec); }
.libelle { flex-shrink: 0; padding: 0 6px; border-radius: 4px; background: var(--releve); font-size: 11px; line-height: 18px; color: var(--sec); }
.poids { display: flex; align-items: center; justify-content: flex-end; gap: 8px; white-space: nowrap; }
.pj { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; color: var(--sec); }
.jauge { display: block; width: 64px; height: 4px; border-radius: 2px; background: var(--releve); overflow: hidden; }
.jauge span { display: block; height: 100%; border-radius: 2px; background: var(--acc); }
.taille { min-width: 56px; font-size: 12px; text-align: right; }
.attente { display: flex; flex-direction: column; justify-content: center; gap: 8px; }
.attente span { display: block; height: 10px; width: 40%; border-radius: 4px; background: var(--releve); }
.attente span + span { width: 65%; }
.erreur { margin: 8px; padding: 12px; border-radius: 10px; background: var(--erreur-doux); color: var(--erreur); }
.aide { margin: 0; }
/* Ecran sans survol (tactile) : les boutons de ligne sont toujours visibles. */
@media (hover: none) { .action { opacity: 1; } }
/* Ecran etroit (voir ecran.js) : cases et boutons a la taille du doigt, lignes
   allegees, actions de la selection dans une barre en bas. */
.barre-bas { flex: 0 0 auto; display: flex; border-top: 1px solid var(--champ-bord); background: var(--carte); }
.barre-bas button { flex: 1 1 0; min-width: 0; min-height: 56px; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 2px; padding: 6px 2px; border: 0; background: transparent; color: var(--sec); font-size: 11px; }
.barre-bas button span { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.barre-bas button.fort { color: var(--acc); font-weight: 500; }
.barre-bas button:active { background: var(--releve); }
:root[data-etroit] .aide { display: none; }
:root[data-etroit] .case { flex-basis: 44px; align-self: stretch; align-items: center; }
:root[data-etroit] .case input { width: 20px; height: 20px; }
:root[data-etroit] .barre { padding-right: 8px; }
:root[data-etroit] .infos { max-width: calc(100% - 60px); gap: 2px 12px; }
:root[data-etroit] .barre .muet { display: none; }
:root[data-etroit] .segments button { min-height: 36px; padding: 0 10px; }
:root[data-etroit] .lien { min-height: 40px; }
:root[data-etroit] .ligne { user-select: none; -webkit-user-select: none; -webkit-touch-callout: none; }
:root[data-etroit] .corps { column-gap: 8px; padding: 0 2px; }
:root[data-etroit] .adresse, :root[data-etroit] .jauge { display: none; }
:root[data-etroit] .taille { min-width: 0; }
:root[data-etroit] .action { opacity: 1; flex-basis: 44px; height: 44px; margin: 0 2px; }
</style>
