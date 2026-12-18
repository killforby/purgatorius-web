<script setup>
// Bilan du Purgatoire (panneau de droite de la revue) : place liberee, boite
// avant et apres, quelques chiffres, et les actions sur tout le Purgatoire.
// Mise a la corbeille en deux temps (le bouton, puis la confirmation qui
// rappelle nombre et taille) ; pendant, son avancement remplace le bouton.
import { computed, ref, watch } from 'vue';
import { t } from '../i18n.js';
import { courant, tf } from '../fournisseurs.js';
import { fmtNombre, fmtTaille } from '../format.js';
import CorbeilleOutlook from './CorbeilleOutlook.vue';

const props = defineProps({
  etat: { type: Object, default: null },
  avancement: { type: Object, default: null }, // { etape, faits, total } pendant la mise a la corbeille (etape : verification, puis deplacement)
  // Boite Outlook : l'apercu du Purgatoire par dossier et de la corbeille
  // (voir CorbeilleOutlook), a la place du bouton unique de Gmail. null : Gmail.
  outlook: { type: Object, default: null },
  // Boite en lecture seule (IMAP generique, premiere etape) : le Purgatoire
  // se remplit et se vide, mais rien ne part a la corbeille.
  lectureSeule: { type: Boolean, default: false },
  occupe: { type: Boolean, default: false }, // synchro du compte en cours
  plein: { type: Boolean, default: false }, // ecran etroit : plein ecran, avec un bouton de retour (fermer)
});
// corbeille : sans donnee pour Gmail ; { dossiers, attendu } pour Outlook.
// vidage (Outlook) : { attendu }.
const emit = defineEmits(['vider', 'corbeille', 'vidage', 'fermer']);
const confirmer = ref(false);
// Le Purgatoire change (retrait, envoi) : la confirmation repart de zero.
watch(() => [props.etat?.nombre, props.etat?.taille], () => { confirmer.value = false; });

function confirmerCorbeille() {
  confirmer.value = false;
  emit('corbeille');
}

const e = computed(() => props.etat || { nombre: 0, taille: 0, pj: 0, nonLus: 0, totalNombre: 0, totalTaille: 0 });
const apres = computed(() => Math.max(0, e.value.totalTaille - e.value.taille));
const partApres = computed(() => (e.value.totalTaille ? (apres.value / e.value.totalTaille) * 100 : 0) + '%');
const vide = computed(() => e.value.nombre === 0);
// Texte de l'avancement : verification, puis deplacement ou suppression.
const texteAvancement = computed(() => {
  const a = props.avancement;
  if (!a) return '';
  const cle = a.etape === 'verification' ? (props.outlook ? (courant.fournisseur === 'imap' ? 'bilanMs.verification.imap' : 'bilanMs.verification') : 'bilan.verification') : a.etape === 'suppression' ? 'bilanMs.suppression' : 'bilan.enCours';
  return t(cle, { faits: fmtNombre(a.faits), total: fmtNombre(a.total) });
});
</script>

<template>
  <aside class="bilan" :class="{ plein }" :aria-label="t('bilan.titre')">
    <!-- Ecran etroit : le panneau s'ouvre en plein ecran par-dessus la carte. -->
    <div v-if="plein" class="barre-retour">
      <button type="button" class="retour" @click="emit('fermer')">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M15 6l-6 6 6 6" /></svg>{{ t('tel.retour') }}
      </button>
    </div>
    <div class="tete">
      <span class="sec">{{ t('bilan.place') }}</span>
      <span class="mono gros">{{ fmtTaille(e.taille) }}</span>
    </div>
    <div class="barres">
      <div>
        <div class="legende"><span class="sec">{{ t('bilan.aujourdhui') }}</span><span class="mono">{{ fmtTaille(e.totalTaille) }}</span></div>
        <div class="piste pleine" />
      </div>
      <div>
        <div class="legende"><span class="sec">{{ t('bilan.apres') }}</span><span class="mono">{{ fmtTaille(apres) }}</span></div>
        <div class="piste"><span :style="{ width: partApres }" /></div>
      </div>
    </div>
    <dl class="chiffres">
      <div><dt>{{ t('bilan.messages') }}</dt><dd class="mono">{{ fmtNombre(e.nombre) }}</dd></div>
      <div><dt>{{ t('bilan.pj') }}</dt><dd class="mono">{{ fmtTaille(e.pj) }}</dd></div>
      <div><dt>{{ t('bilan.nonLus') }}</dt><dd class="mono">{{ fmtNombre(e.nonLus) }}</dd></div>
    </dl>
    <div class="actions">
      <p v-if="avancement" class="encours" role="status">
        {{ texteAvancement }}
        <span class="piste"><span :style="{ width: (avancement.total ? (avancement.faits / avancement.total) * 100 : 0) + '%' }" /></span>
      </p>
      <template v-else-if="lectureSeule">
        <p class="note">{{ t('imap.purgatoire') }}</p>
        <button type="button" class="btn btn-secondaire" :disabled="vide" @click="emit('vider')">{{ t('bilan.toutRetirer') }}</button>
      </template>
      <CorbeilleOutlook v-else-if="outlook" :apercu="outlook" :occupe="occupe" @corbeille="emit('corbeille', $event)" @vidage="emit('vidage', $event)">
        <button type="button" class="btn btn-secondaire" :disabled="vide" @click="emit('vider')">{{ t('bilan.toutRetirer') }}</button>
      </CorbeilleOutlook>
      <div v-else-if="confirmer" class="confirmation" role="group" :aria-label="t('bilan.confirmerOui')">
        <p>{{ t(e.nombre > 1 ? 'bilan.confirmer' : 'bilan.confirmer1', { n: fmtNombre(e.nombre), taille: fmtTaille(e.taille) }) }}</p>
        <div class="boutons">
          <button type="button" class="btn btn-secondaire" @click="confirmer = false">{{ t('commun.annuler') }}</button>
          <button type="button" class="btn btn-principal" @click="confirmerCorbeille">{{ t('bilan.confirmerOui') }}</button>
        </div>
      </div>
      <button v-else type="button" class="btn btn-principal" :disabled="vide" @click="confirmer = true">
        {{ t(vide ? 'bilan.corbeille0' : e.nombre > 1 ? 'bilan.corbeille' : 'bilan.corbeille1', { n: fmtNombre(e.nombre) }) }}
      </button>
      <template v-if="!lectureSeule && (!outlook || avancement)">
        <button type="button" class="btn btn-secondaire" :disabled="vide || !!avancement" @click="emit('vider')">{{ t('bilan.toutRetirer') }}</button>
        <p class="note">{{ outlook ? tf('bilanMs.trente') : t('bilan.trente') }}</p>
      </template>
    </div>
  </aside>
</template>

<style scoped>
.bilan { flex: 0 0 312px; min-width: 0; background: var(--carte); border-left: 1px solid var(--trait); padding: 24px 20px; box-sizing: border-box; display: flex; flex-direction: column; gap: 24px; overflow-y: auto; }
.tete { display: flex; flex-direction: column; gap: 4px; }
.sec { font-size: 13px; color: var(--sec); }
.gros { font-size: 32px; font-weight: 500; line-height: 1.1; }
.barres { display: flex; flex-direction: column; gap: 12px; }
.barres > div { display: flex; flex-direction: column; gap: 4px; }
.legende { display: flex; justify-content: space-between; font-size: 13px; }
.piste { display: flex; height: 8px; border-radius: 4px; overflow: hidden; background: var(--releve); }
.piste.pleine { background: var(--muet); }
.piste span { display: block; height: 100%; background: var(--acc); }
.chiffres { margin: 0; display: flex; flex-direction: column; }
.chiffres div { display: flex; justify-content: space-between; gap: 12px; padding: 8px 0; border-bottom: 1px solid var(--trait); }
dt { color: var(--sec); }
dd { margin: 0; }
.actions { display: flex; flex-direction: column; gap: 8px; margin-top: auto; }
.actions .btn { min-height: 44px; padding: 0 8px; font-size: 13px; }
.note { margin: 0; font-size: 12px; line-height: 18px; color: var(--muet); }
.confirmation { display: flex; flex-direction: column; gap: 8px; padding: 12px; border-radius: 10px; background: var(--releve); }
.confirmation p { margin: 0; font-size: 13px; line-height: 20px; }
.confirmation .boutons { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.encours { margin: 0; display: flex; flex-direction: column; gap: 8px; font-size: 13px; }
/* Ecran etroit (voir ecran.js) : plein ecran, barre de retour en haut. */
.barre-retour { position: sticky; top: 0; z-index: 1; flex: 0 0 auto; margin: 0 -16px; padding: 6px 8px; background: var(--carte); border-bottom: 1px solid var(--trait); }
.retour { display: inline-flex; align-items: center; gap: 4px; min-height: 44px; padding: 0 12px 0 6px; border: 0; border-radius: 8px; background: transparent; color: var(--txt); font-size: 15px; }
.bilan.plein { position: fixed; inset: 0; z-index: 30; flex: none; border-left: 0; padding: 0 16px 16px; gap: 20px; }
.bilan.plein .actions .btn { min-height: 48px; font-size: 14px; }
</style>
