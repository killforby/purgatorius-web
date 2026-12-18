<script setup>
// Actions de la revue du Purgatoire pour une boite Outlook, les deux seules
// qui ecrivent dans la boite. Chacune en deux temps (le bouton, puis une
// confirmation qui rappelle nombre et taille).
//  - Mettre a la corbeille : le Purgatoire est detaille dossier par dossier,
//    une case par dossier decide de ce qui part. Ce qui est deja a la
//    corbeille, et la boite d'envoi, ne se cochent pas.
//  - Vider la corbeille : suppression definitive de ce que la corbeille
//    contenait a la derniere synchro.
import { computed, ref, watch } from 'vue';
import { t } from '../i18n.js';
import { tf } from '../fournisseurs.js';
import { fmtNombre, fmtTaille } from '../format.js';
import { libelleDossier } from '../axes.js';

const props = defineProps({
  apercu: { type: Object, required: true }, // { lignes: [{ dossier, role, nombre, taille, deplacable }], corbeilleNombre, corbeilleTaille }
  occupe: { type: Boolean, default: false }, // synchro en cours : le contenu de la corbeille n'est pas a jour
});
const emit = defineEmits(['corbeille', 'vidage']);

const mode = ref(''); // '' | 'corbeille' | 'vidage'
const decoches = ref(new Set()); // dossiers deplacables que la personne a decoches

const lignes = computed(() => props.apercu.lignes || []);
const deplacables = computed(() => lignes.value.filter((l) => l.deplacable));
const coche = (l) => l.deplacable && !decoches.value.has(l.dossier);
const somme = (ls) => ls.reduce((s, l) => ({ nombre: s.nombre + l.nombre, taille: s.taille + l.taille }), { nombre: 0, taille: 0 });
const possible = computed(() => somme(deplacables.value)); // tout ce qui peut partir
const choisi = computed(() => somme(lignes.value.filter(coche))); // ce qui est coche

// Le Purgatoire ou la corbeille changent : toute confirmation repart de zero.
watch(() => JSON.stringify(props.apercu), () => { mode.value = ''; decoches.value = new Set(); });

function basculer(l) {
  const s = new Set(decoches.value);
  if (s.has(l.dossier)) s.delete(l.dossier); else s.add(l.dossier);
  decoches.value = s;
}

function confirmerCorbeille() {
  const dossiers = lignes.value.filter(coche).map((l) => l.dossier);
  const attendu = choisi.value.nombre;
  mode.value = '';
  if (attendu) emit('corbeille', { dossiers, attendu });
}

function confirmerVidage() {
  const attendu = props.apercu.corbeilleNombre;
  mode.value = '';
  if (attendu) emit('vidage', { attendu });
}
</script>

<template>
  <div v-if="mode === 'corbeille'" class="confirmation" role="group" :aria-label="tf('bilanMs.choisir')">
    <p>{{ tf('bilanMs.choisir') }}</p>
    <ul class="dossiers">
      <li v-for="l in lignes" :key="l.dossier" :class="{ fige: !l.deplacable }">
        <label>
          <input type="checkbox" :checked="coche(l)" :disabled="!l.deplacable" @change="basculer(l)">
          <span class="nom" :title="libelleDossier(l.dossier)">{{ libelleDossier(l.dossier) }}</span>
          <span class="mono compte">{{ fmtNombre(l.nombre) }} · {{ fmtTaille(l.taille) }}</span>
        </label>
        <span v-if="!l.deplacable" class="raison">{{ t(l.role === 'corbeille' ? 'bilanMs.dejaCorbeille' : 'bilanMs.jamaisDeplace') }}</span>
      </li>
    </ul>
    <p class="total" role="status">{{ t(choisi.nombre > 1 ? 'bilanMs.total' : 'bilanMs.total1', { n: fmtNombre(choisi.nombre), taille: fmtTaille(choisi.taille) }) }}</p>
    <div class="boutons">
      <button type="button" class="btn btn-secondaire" @click="mode = ''">{{ t('commun.annuler') }}</button>
      <button type="button" class="btn btn-principal" :disabled="!choisi.nombre" @click="confirmerCorbeille">{{ t('bilan.confirmerOui') }}</button>
    </div>
  </div>
  <button v-else type="button" class="btn btn-principal" :disabled="!possible.nombre" @click="mode = 'corbeille'">
    {{ t(!possible.nombre ? 'bilan.corbeille0' : possible.nombre > 1 ? 'bilan.corbeille' : 'bilan.corbeille1', { n: fmtNombre(possible.nombre) }) }}
  </button>
  <slot />
  <p class="note">{{ tf('bilanMs.trente') }}</p>

  <div class="vidage">
    <div class="legende"><span class="sec">{{ tf('bilanMs.corbeille') }}</span><span class="mono">{{ fmtNombre(apercu.corbeilleNombre) }} · {{ fmtTaille(apercu.corbeilleTaille) }}</span></div>
    <div v-if="mode === 'vidage'" class="confirmation" role="group" :aria-label="t('bilanMs.vider')">
      <p>{{ tf(apercu.corbeilleNombre > 1 ? 'bilanMs.viderConfirmer' : 'bilanMs.viderConfirmer1', { n: fmtNombre(apercu.corbeilleNombre), taille: fmtTaille(apercu.corbeilleTaille) }) }}</p>
      <div class="boutons">
        <button type="button" class="btn btn-secondaire" @click="mode = ''">{{ t('commun.annuler') }}</button>
        <button type="button" class="btn danger" @click="confirmerVidage">{{ t('bilanMs.viderOui') }}</button>
      </div>
    </div>
    <button v-else type="button" class="btn btn-secondaire" :disabled="!apercu.corbeilleNombre || occupe" @click="mode = 'vidage'">{{ t('bilanMs.vider') }}</button>
    <p class="note">{{ t(occupe ? 'bilanMs.noteSynchro' : 'bilanMs.noteVidage') }}</p>
  </div>
</template>

<style scoped>
.btn { min-height: 44px; padding: 0 8px; font-size: 13px; }
.note { margin: 0; font-size: 12px; line-height: 18px; color: var(--muet); }
.sec { font-size: 13px; color: var(--sec); }
.confirmation { display: flex; flex-direction: column; gap: 8px; padding: 12px; border-radius: 10px; background: var(--releve); }
.confirmation p { margin: 0; font-size: 13px; line-height: 20px; }
.confirmation .boutons { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.dossiers { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
.dossiers li { display: flex; flex-direction: column; padding: 6px 0; border-bottom: 1px solid var(--trait); }
.dossiers li:last-child { border-bottom: 0; }
.dossiers label { display: flex; align-items: center; gap: 8px; min-height: 28px; font-size: 13px; cursor: pointer; }
.dossiers li.fige label { cursor: default; color: var(--sec); }
.dossiers input { flex: 0 0 auto; width: 16px; height: 16px; margin: 0; accent-color: var(--acc); }
.nom { flex: 1 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.compte { flex: 0 0 auto; font-size: 12px; color: var(--sec); }
.raison { padding-left: 24px; font-size: 12px; line-height: 16px; color: var(--muet); }
.total { font-weight: 500; }
.vidage { display: flex; flex-direction: column; gap: 8px; margin-top: 8px; padding-top: 16px; border-top: 1px solid var(--trait); }
.legende { display: flex; justify-content: space-between; align-items: baseline; gap: 12px; font-size: 13px; }
.danger { background: var(--erreur); color: #fff; }
</style>
