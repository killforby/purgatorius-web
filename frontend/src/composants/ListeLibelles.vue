<script setup>
// Liste des libelles d'une boite Gmail, dans le flanc de la carte : le
// pendant de la liste des dossiers d'une boite Outlook. Chaque libelle a sa
// ligne, avec ce que la carte en montre (nombre et taille, memes filtres) ;
// un clic ne garde que ses messages, un second clic (ou « Tous les
// messages ») retire le filtre. Un message qui porte deux libelles compte
// sous les deux, comme dans Gmail : les nombres ne s'additionnent pas. Les
// libelles sans message a montrer sont grises. Le titre replie la liste
// (memorise dans ce navigateur ; facultatif).
// En bas de la liste, le spam et la corbeille : Gmail ne les range pas dans
// « Tous les messages », ils ont leur propre carte (vueGmail.js). Leurs
// nombres ne suivent pas les filtres de la carte du compte : ce sont ceux de
// la derniere synchronisation.
import { computed, ref, watch } from 'vue';
import { t } from '../i18n.js';
import { fmtNombre, fmtTaille } from '../format.js';
import { LIBELLE_SANS, libelleGmail } from '../axes.js';

const props = defineProps({
  lignes: { type: Array, required: true }, // [{ libelle, nombre, taille }], dans l'ordre a montrer
  actif: { type: String, default: '' }, // libelle du filtre en place ('' : aucun)
  // Spam et corbeille (RebutGmail) : { synchronise, indesirables, corbeille },
  // chacun { dossier, nombre, taille } ; null tant que rien n'est su.
  rebut: { type: Object, default: null },
  role: { type: String, default: '' }, // 'indesirables' ou 'corbeille' : celui que la carte montre ('' : aucun)
  ailleurs: { type: Boolean, default: false }, // la carte montre le spam et la corbeille, pas les messages du compte
});
// choisir(libelle) : '' retire le filtre. rebut(role) : ouvre le spam ou la
// corbeille (un second clic revient a tous les messages). vider(role) :
// demande a vider le spam ou la corbeille (la fenetre de confirmation suit).
const emit = defineEmits(['choisir', 'rebut', 'vider']);
const titreVidage = (role) => t(role === 'corbeille' ? 'vidageCorb.titre' : 'vidageInd.titre.gmail');

function lirePref() { try { return localStorage.getItem('purgatorius.libelles') !== '0'; } catch (_) { return true; } }
const ouvert = ref(lirePref());
watch(ouvert, (v) => { try { localStorage.setItem('purgatorius.libelles', v ? '1' : '0'); } catch (_) { /* facultatif */ } });

// « Sans libelle » n'a sa ligne que s'il y a de tels messages (ou si c'est le
// filtre en place).
const montrees = computed(() => props.lignes.filter((l) => l.libelle !== LIBELLE_SANS || l.nombre > 0 || l.libelle === props.actif));

// Spam et corbeille : avant leur premiere synchronisation, les deux lignes
// sont la, sans nombre ; ensuite, seulement celles des dossiers que Gmail
// montre (on peut en masquer un dans les reglages IMAP de Gmail).
const lignesRebut = computed(() => {
  const r = props.rebut;
  if (!r) return [];
  return ['indesirables', 'corbeille']
    .map((role) => ({ role, connu: !!r[role]?.dossier, nombre: r[role]?.nombre || 0, taille: r[role]?.taille || 0 }))
    .filter((l) => !r.synchronise || l.connu || l.role === props.role);
});
function compteRebut(l) {
  if (!l.connu) return t('rebut.pasEncore');
  return l.nombre ? fmtNombre(l.nombre) + ' · ' + fmtTaille(l.taille) : t('dossiers.vide');
}
</script>

<template>
  <section class="libelles">
    <h2>
      <button type="button" class="titre" :aria-expanded="ouvert" aria-controls="liste-libelles" @click="ouvert = !ouvert">
        <span id="titre-libelles">{{ t('libelles.titre') }}</span>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" :class="{ replie: !ouvert }"><path d="M6 9l6 6 6-6" /></svg>
      </button>
    </h2>
    <ul v-show="ouvert" id="liste-libelles" aria-labelledby="titre-libelles">
      <li>
        <button type="button" :class="{ actif: !actif && !ailleurs }" :aria-current="!actif && !ailleurs ? 'true' : undefined" @click="emit('choisir', '')">
          <span class="nom">{{ t('libelles.tous') }}</span>
        </button>
      </li>
      <li v-for="l in montrees" :key="l.libelle">
        <button type="button" :class="{ actif: l.libelle === actif }" :disabled="!l.nombre && l.libelle !== actif" :aria-current="l.libelle === actif ? 'true' : undefined" @click="emit('choisir', l.libelle === actif ? '' : l.libelle)">
          <span class="nom">{{ libelleGmail(l.libelle) }}</span>
          <span class="compte">{{ l.nombre ? fmtNombre(l.nombre) + ' · ' + fmtTaille(l.taille) : t('dossiers.vide') }}</span>
        </button>
      </li>
      <li v-for="(l, i) in lignesRebut" :key="'rebut-' + l.role" :class="{ 'a-part': i === 0 }">
        <button type="button" :class="{ actif: l.role === role }" :disabled="l.connu && !l.nombre && l.role !== role" :aria-current="l.role === role ? 'true' : undefined" @click="emit('rebut', l.role)">
          <span class="nom">{{ t('rebut.' + l.role) }}</span>
          <span class="compte">{{ compteRebut(l) }}</span>
        </button>
        <button v-if="l.connu && l.nombre" type="button" class="vider" aria-haspopup="dialog" :title="titreVidage(l.role)" :aria-label="titreVidage(l.role)" @click="emit('vider', l.role)">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 7h16" /><path d="M9 7V4.5h6V7" /><path d="M6.5 7l1 13h9l1-13" /><path d="M10 11.5l4 4" /><path d="M14 11.5l-4 4" /></svg>
        </button>
      </li>
    </ul>
    <p v-show="ouvert" class="aide">{{ t('libelles.aide') }}</p>
  </section>
</template>

<style scoped>
h2 { margin: 0 0 4px; padding: 0; font-size: 13px; font-weight: 500; color: var(--muet); }
ul { list-style: none; margin: 0; padding: 0; }
li { display: flex; align-items: flex-start; gap: 2px; }
li > button:first-child { flex: 1 1 auto; min-width: 0; }
.vider { flex: 0 0 auto; width: 28px; padding: 0; align-items: center; justify-content: center; color: var(--sec); }
.vider:hover:not(:disabled) { color: var(--erreur); }
.titre { justify-content: space-between; align-items: center; min-height: 24px; color: var(--muet); font-weight: 500; }
.titre svg { flex: 0 0 auto; transition: transform 0.15s; }
.titre svg.replie { transform: rotate(-90deg); }
button { display: flex; align-items: baseline; gap: 6px; width: 100%; min-height: 28px; padding: 4px 8px; border: 0; border-radius: 6px; background: transparent; color: var(--txt); font-size: 13px; text-align: left; cursor: pointer; }
button:hover:not(:disabled) { background: var(--releve); }
button.actif { background: var(--releve); font-weight: 500; }
button:disabled { color: var(--muet); cursor: default; }
/* Un nom long passe a la ligne : rien n'est coupe, pas besoin d'infobulle. */
.nom { flex: 1 1 auto; min-width: 0; overflow-wrap: anywhere; }
.compte { flex: 0 0 auto; font-size: 12px; font-variant-numeric: tabular-nums; color: var(--sec); }
button:disabled .compte { color: var(--muet); }
.aide { margin: 4px 8px 0; font-size: 12px; color: var(--muet); }
/* Spam et corbeille : a part des libelles, sous un filet. */
.a-part { margin-top: 4px; padding-top: 4px; border-top: 1px solid var(--trait); }
/* Ecran etroit : lignes a la taille du doigt. */
:root[data-etroit] button { min-height: 40px; align-items: center; font-size: 14px; }
:root[data-etroit] .vider { width: 40px; }
</style>
