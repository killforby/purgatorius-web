<script setup>
// Apercu d'un message d'une boite Outlook : son texte et la liste de ses
// pieces jointes, lus dans la boite a la demande. Texte seul : ni image, ni
// lien, ni mise en forme (rien n'appelle l'exterieur). Lecture seule : le
// message n'est pas marque comme lu, aucune piece jointe n'est telechargee,
// rien n'est garde.
//
// Un clic sur « Afficher le message » suffit pour la suite : tant que
// l'apercu n'est pas masque, il se charge pour chaque message choisi
// (memorise dans ce navigateur integre ; facultatif).
import { onBeforeUnmount, ref, watch } from 'vue';
import { ApercuMessageOutlook } from '../../wailsjs/go/app/App';
import { t } from '../i18n.js';
import { courant } from '../fournisseurs.js';
import { fmtNombre, fmtTaille } from '../format.js';
import { texteErreurSynchro } from '../erreurs.js';

const props = defineProps({
  compteId: { type: String, required: true },
  uid: { type: Number, required: true }, // identifiant du message dans le cache
  demande: { type: Number, default: 0 }, // change quand l'apercu est demande d'ailleurs (menu des actions)
});

function lirePref() { try { return localStorage.getItem('purgatorius.apercu') === '1'; } catch (_) { return false; } }
function ecrirePref(v) { try { localStorage.setItem('purgatorius.apercu', v ? '1' : '0'); } catch (_) { /* facultatif */ } }

const voulu = ref(lirePref()); // l'apercu s'affiche de lui-meme
const etat = ref('repos'); // repos | chargement | pret | erreur
const apercu = ref(null);
const erreur = ref('');
let demande = 0; // seule la reponse de la derniere demande compte
let minuterie = 0;

function texteErreur(r) {
  if (r.code === 'apercu_absent') return t('apercu.absent');
  if (r.code === 'numerotation') return t('apercu.numerotation');
  if (r.code === 'ms_limite') return t('apercu.limite');
  return texteErreurSynchro(courant.fournisseur === 'imap' ? courant : { fournisseur: 'microsoft' }, r.code, r.detail);
}

async function charger() {
  clearTimeout(minuterie);
  const n = ++demande;
  etat.value = 'chargement';
  apercu.value = null;
  erreur.value = '';
  try {
    const r = await ApercuMessageOutlook(props.compteId, props.uid);
    if (n !== demande) return;
    if (r.ok) {
      apercu.value = r;
      etat.value = 'pret';
    } else if (r.code === 'annulee') {
      etat.value = 'repos';
    } else {
      erreur.value = texteErreur(r);
      etat.value = 'erreur';
    }
  } catch (e) {
    if (n !== demande) return;
    erreur.value = String(e);
    etat.value = 'erreur';
  }
}

function afficher() {
  voulu.value = true;
  ecrirePref(true);
  charger();
}

function masquer() {
  clearTimeout(minuterie);
  demande++;
  voulu.value = false;
  ecrirePref(false);
  etat.value = 'repos';
  apercu.value = null;
  erreur.value = '';
}

// Autre message : l'apercu precedent s'efface. S'il est voulu, le nouveau se
// charge apres un court delai, pour ne pas interroger la boite a chaque ligne
// quand on parcourt la liste.
watch(() => [props.compteId, props.uid], () => {
  clearTimeout(minuterie);
  demande++;
  apercu.value = null;
  erreur.value = '';
  if (!voulu.value) { etat.value = 'repos'; return; }
  etat.value = 'chargement';
  minuterie = setTimeout(charger, 350);
}, { immediate: true });

// Demande venue du menu des actions : comme un clic sur « Afficher le
// message ». Apres le changement de message, que l'observateur du dessus
// traite d'abord.
watch(() => props.demande, () => afficher());

onBeforeUnmount(() => { clearTimeout(minuterie); demande++; });
</script>

<template>
  <section class="apercu" :aria-busy="etat === 'chargement'">
    <button v-if="etat === 'repos'" type="button" class="btn btn-secondaire" @click="afficher">{{ t('apercu.afficher') }}</button>
    <template v-else>
      <div class="titre-section">
        <h3>{{ t('apercu.titre') }}</h3>
        <button type="button" class="lien" @click="masquer">{{ t('apercu.masquer') }}</button>
      </div>
      <p v-if="etat === 'chargement'" class="aide" role="status">{{ t('apercu.chargement') }}</p>
      <template v-else-if="etat === 'erreur'">
        <p class="erreur" role="alert">{{ erreur }}</p>
        <button type="button" class="btn btn-secondaire" @click="charger">{{ t('apercu.reessayer') }}</button>
      </template>
      <template v-else-if="apercu">
        <!-- Interpolation : le texte est affiche tel quel, jamais interprete. -->
        <div v-if="apercu.texte" class="texte" tabindex="0" :aria-label="t('apercu.titre')">{{ apercu.texte }}</div>
        <p v-else class="aide">{{ t('apercu.sansTexte') }}</p>
        <p v-if="apercu.tronque" class="aide">{{ t('apercu.tronque') }}</p>
        <p v-if="apercu.depuisHtml && apercu.texte" class="aide">{{ t('apercu.depuisHtml') }}</p>
        <div class="fichiers">
          <h3>{{ apercu.pieces.length ? t('apercu.pieces', { n: fmtNombre(apercu.pieces.length) }) : t('apercu.sansPiece') }}</h3>
          <ol v-if="apercu.pieces.length">
            <li v-for="(p, i) in apercu.pieces" :key="i">
              <span class="nom">{{ p.nom || t('apercu.sansNom') }}<span v-if="p.integree" class="marque">{{ ' ' + t('apercu.integree') }}</span></span>
              <span class="mono sec">{{ fmtTaille(p.taille) }}</span>
            </li>
          </ol>
          <p v-if="apercu.incomplet" class="aide">{{ t('apercu.incomplet') }}</p>
        </div>
        <p class="aide">{{ t('apercu.note') }}</p>
      </template>
    </template>
  </section>
</template>

<style scoped>
.apercu { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
h3 { margin: 0; font-size: 14px; font-weight: 500; }
p { margin: 0; }
.titre-section { display: flex; justify-content: space-between; align-items: baseline; gap: 8px; }
.lien { padding: 0; border: 0; background: none; color: var(--sec); font-size: 13px; text-decoration: underline; cursor: pointer; }
.lien:hover { color: var(--txt); }
/* Le texte garde ses retours a la ligne ; un mot ou une adresse trop longs
   passent a la ligne au lieu d'elargir le panneau. */
.texte { box-sizing: border-box; max-height: 320px; overflow-y: auto; padding: 12px; border: 1px solid var(--trait); border-radius: 8px; background: var(--bg); font-size: 13px; line-height: 19px; white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
.erreur { font-size: 13px; color: var(--erreur); }
.fichiers { display: flex; flex-direction: column; gap: 6px; margin-top: 4px; }
ol { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 4px; font-size: 13px; }
li { display: flex; justify-content: space-between; align-items: baseline; gap: 8px; min-height: 24px; }
.nom { flex: 1 1 auto; min-width: 0; overflow-wrap: anywhere; }
.marque { font-size: 12px; color: var(--muet); }
.sec { flex: 0 0 auto; color: var(--sec); }
/* Ecran etroit : le texte defile avec le panneau, pas dans son cadre. */
:root[data-etroit] .texte { max-height: none; font-size: 14px; line-height: 21px; }
:root[data-etroit] .lien { min-height: 40px; }
</style>
