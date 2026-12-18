// Apparence de l'interface, reglee dans l'ecran Administration : le theme
// (celui du systeme, clair ou sombre) et le mode daltonien.
//
// Le theme choisi est pose sur la racine du document (data-theme), que les
// feuilles de style lisent ; sans lui, elles suivent le systeme. Le mode
// daltonien (data-daltonien) remplace les teintes de la carte par une palette
// faite pour rester distincte sans la perception du rouge et du vert, et les
// couleurs d'etat (vert « fait », rouge « erreur ») par du bleu et de
// l'orange.
import { reactive } from 'vue';

// version : avance a chaque changement d'apparence, y compris quand le
// systeme passe du clair au sombre ; ce qui se dessine hors des feuilles de
// style (la carte) s'y abonne.
export const apparence = reactive({ theme: '', daltonien: false, version: 0 });

const sombreSysteme = typeof window !== 'undefined' && window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;
if (sombreSysteme) sombreSysteme.addEventListener('change', () => { apparence.version++; });

export function appliquerApparence(r) {
  apparence.theme = r?.theme === 'clair' || r?.theme === 'sombre' ? r.theme : '';
  apparence.daltonien = !!r?.daltonien;
  const racine = document.documentElement;
  if (apparence.theme) racine.dataset.theme = apparence.theme; else delete racine.dataset.theme;
  if (apparence.daltonien) racine.dataset.daltonien = '1'; else delete racine.dataset.daltonien;
  apparence.version++;
}

// estSombre : le theme sombre est celui qui s'affiche (choisi, ou celui du
// systeme).
export function estSombre() {
  if (apparence.theme) return apparence.theme === 'sombre';
  return !!sombreSysteme?.matches;
}
