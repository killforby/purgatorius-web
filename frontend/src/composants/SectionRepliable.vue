<script setup>
// Section repliable de la colonne de gauche : un clic sur le titre la replie
// ou la deplie, et le choix est memorise (dans ce navigateur integre ;
// facultatif). Repliee, elle affiche son reglage en cours a cote du titre,
// pour qu'un filtre actif ne passe pas inapercu.
import { ref, watch } from 'vue';

const props = defineProps({
  cle: { type: String, required: true }, // nom de la section, pour la memoire et les identifiants
  titre: { type: String, required: true },
  resume: { type: String, default: '' }, // reglage en cours, montre quand la section est repliee
});

const clePref = 'purgatorius.section.' + props.cle;
function lirePref() { try { return localStorage.getItem(clePref) !== '0'; } catch (_) { return true; } }
const ouvert = ref(lirePref());
watch(ouvert, (v) => { try { localStorage.setItem(clePref, v ? '1' : '0'); } catch (_) { /* facultatif */ } });
</script>

<template>
  <section class="repliable">
    <h2>
      <button type="button" class="titre" :aria-expanded="ouvert" :aria-controls="'section-' + cle" @click="ouvert = !ouvert">
        <span class="intitule">{{ titre }}<span v-if="!ouvert && resume" class="resume"> : {{ resume }}</span></span>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" :class="{ replie: !ouvert }"><path d="M6 9l6 6 6-6" /></svg>
      </button>
    </h2>
    <div v-show="ouvert" :id="'section-' + cle" class="corps">
      <slot />
    </div>
  </section>
</template>

<style scoped>
.repliable { display: flex; flex-direction: column; gap: 4px; }
h2 { margin: 0; padding: 0; font-size: 13px; font-weight: 500; color: var(--muet); }
.titre { display: flex; align-items: center; justify-content: space-between; gap: 6px; width: 100%; min-height: 24px; padding: 4px 8px; border: 0; border-radius: 6px; background: transparent; color: var(--muet); font: inherit; font-weight: 500; text-align: left; cursor: pointer; }
.titre:hover { background: var(--releve); }
.intitule { flex: 1 1 auto; min-width: 0; overflow-wrap: anywhere; }
.resume { color: var(--txt); font-weight: 400; }
.titre svg { flex: 0 0 auto; transition: transform 0.15s; }
.titre svg.replie { transform: rotate(-90deg); }
.corps { display: flex; flex-direction: column; gap: 4px; }
/* Ecran etroit : titre a la taille du doigt. */
:root[data-etroit] .titre { min-height: 40px; font-size: 14px; }
</style>
