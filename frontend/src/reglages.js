// Reglages de l'ecran Administration, tels qu'ils s'appliquent (rendus par
// Etat au lancement, puis par DefinirReglages a chaque changement). Les
// ecrans les lisent ici ; l'apparence est appliquee au passage.
import { reactive } from 'vue';
import { appliquerApparence } from './apparence.js';

export const reglages = reactive({ periodeSynchro: 60, plafondBlocage: 100, lettresMax: 100, historiqueJours: 365, theme: '', daltonien: false });

export function chargerReglages(r) {
  if (!r) return;
  reglages.periodeSynchro = r.periode_synchro || 60;
  reglages.plafondBlocage = r.plafond_blocage || 100;
  reglages.lettresMax = r.lettres_max || 100;
  reglages.historiqueJours = r.historique_jours || 365;
  reglages.theme = r.theme || '';
  reglages.daltonien = !!r.daltonien;
  appliquerApparence(reglages);
}

// versGo : les reglages sous la forme que DefinirReglages attend.
export function versGo(r) {
  return { periode_synchro: r.periodeSynchro, plafond_blocage: r.plafondBlocage, lettres_max: r.lettresMax, historique_jours: r.historiqueJours, theme: r.theme, daltonien: r.daltonien };
}

// Choix proposes (les memes que dans internal/comptes/reglages.go).
export const PERIODES = [30, 60, 180, 720];
export const PLAFONDS = [10, 25, 50, 100];
export const NOMBRES_LETTRES = [50, 100, 200];
export const DUREES_HISTORIQUE = [90, 365, -1];
