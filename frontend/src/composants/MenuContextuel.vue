<script setup>
// Menu d'actions ouvert a un endroit de l'ecran (clic droit sur une ligne,
// bouton « Actions » de la selection). Il se ferme au choix, a Echap, au clic
// ailleurs, ou quand la page defile ou change de taille.
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue';

const props = defineProps({
  x: { type: Number, required: true },
  y: { type: Number, required: true },
  titre: { type: String, default: '' }, // ce sur quoi porte le menu (« 12 messages »)
  entrees: { type: Array, required: true }, // [{ cle, libelle }]
});
const emit = defineEmits(['choisir', 'fermer']);

const boite = ref(null);
const gauche = ref(props.x);
const haut = ref(props.y);

function dehors(ev) { if (boite.value && !boite.value.contains(ev.target)) emit('fermer'); }
function fermer() { emit('fermer'); }
function touche(ev) {
  if (ev.key === 'Escape') { ev.stopPropagation(); ev.preventDefault(); emit('fermer'); return; }
  if (ev.key !== 'ArrowDown' && ev.key !== 'ArrowUp' && ev.key !== 'Home' && ev.key !== 'End') return;
  ev.preventDefault();
  const items = [...boite.value.querySelectorAll('[role=menuitem]')];
  if (!items.length) return;
  const i = items.indexOf(document.activeElement);
  let j = 0;
  if (ev.key === 'ArrowDown') j = (i + 1) % items.length;
  else if (ev.key === 'ArrowUp') j = (i - 1 + items.length) % items.length;
  else if (ev.key === 'End') j = items.length - 1;
  items[j].focus();
}

onMounted(async () => {
  await nextTick();
  // Le menu reste dans la fenetre.
  const r = boite.value.getBoundingClientRect();
  gauche.value = Math.max(8, Math.min(props.x, window.innerWidth - r.width - 8));
  haut.value = Math.max(8, Math.min(props.y, window.innerHeight - r.height - 8));
  boite.value.querySelector('[role=menuitem]')?.focus();
  // Apres le clic qui l'a ouvert.
  setTimeout(() => {
    window.addEventListener('pointerdown', dehors, true);
    window.addEventListener('contextmenu', dehors, true);
  }, 0);
  window.addEventListener('resize', fermer);
  window.addEventListener('scroll', fermer, true);
  window.addEventListener('blur', fermer);
});
onBeforeUnmount(() => {
  window.removeEventListener('pointerdown', dehors, true);
  window.removeEventListener('contextmenu', dehors, true);
  window.removeEventListener('resize', fermer);
  window.removeEventListener('scroll', fermer, true);
  window.removeEventListener('blur', fermer);
});
</script>

<template>
  <div ref="boite" class="menu" role="menu" :aria-label="titre" :style="{ left: gauche + 'px', top: haut + 'px' }" @keydown="touche">
    <p v-if="titre" class="titre">{{ titre }}</p>
    <button v-for="e in entrees" :key="e.cle" type="button" role="menuitem" @click="emit('choisir', e.cle)">{{ e.libelle }}</button>
  </div>
</template>

<style scoped>
.menu { position: fixed; z-index: 40; min-width: 220px; max-width: 320px; padding: 4px; display: flex; flex-direction: column; border-radius: 12px; background: var(--carte); box-shadow: inset 0 0 0 1px var(--trait), 0 8px 24px rgba(0, 0, 0, 0.16); }
.titre { margin: 0; padding: 6px 12px 4px; font-size: 12px; color: var(--muet); }
button { display: block; width: 100%; min-height: 36px; padding: 6px 12px; border: 0; border-radius: 8px; background: transparent; color: var(--txt); font-size: 14px; text-align: left; cursor: pointer; }
button:hover, button:focus-visible { background: var(--releve); outline: 0; }
/* Ecran etroit : le menu monte du bas de l'ecran, sur toute la largeur ;
   l'ombre large assombrit ce qui est derriere. */
:root[data-etroit] .menu { left: 0 !important; right: 0; top: auto !important; bottom: 0; min-width: 0; max-width: none; padding: 8px 8px 12px; border-radius: 16px 16px 0 0; box-shadow: 0 0 0 100vmax rgba(0, 0, 0, 0.32); }
:root[data-etroit] .titre { padding: 8px 12px; font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
:root[data-etroit] button { min-height: 48px; font-size: 15px; }
</style>
