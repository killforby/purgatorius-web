// Ce que l'interface propose selon le fournisseur du compte ('gmail',
// 'microsoft' ou 'imap' : boite IMAP generique, Orange, Free, Infomaniak...).
import { reactive } from 'vue';
import { t } from './i18n.js';
import { textes } from './locales.js';

// Boite lue dossier par dossier (Outlook, IMAP generique) : axe « Dossier »,
// liste des dossiers, apercu d'un message, recherche dans le texte.
export function aDossiers(compte) {
  return compte?.fournisseur === 'microsoft' || compte?.fournisseur === 'imap';
}

// Boite en lecture seule : rien ne s'y ecrit (boite IMAP generique dont le
// serveur ne designe pas sa corbeille, ou pas encore synchronisee).
// L'application le dit elle-meme (CompteVue.lectureSeule).
export function lectureSeule(compte) {
  return !!compte?.lectureSeule;
}

// Ecritures d'une boite a dossiers (corbeille par dossier, indesirables,
// vidages, desinscription, expediteurs bloques, Newsletters) : boite Outlook,
// ou boite IMAP generique dont le serveur les permet.
export function ecritOutlook(compte) {
  return compte?.fournisseur === 'microsoft' || (compte?.fournisseur === 'imap' && !lectureSeule(compte));
}

// Le compte affiche (un seul a la fois), pour les composants qui ne recoivent
// que son identifiant : de quoi choisir leurs textes.
export const courant = reactive({ fournisseur: 'gmail', hote: '' });
export function definirCourant(compte) {
  courant.fournisseur = compte?.fournisseur || 'gmail';
  courant.hote = compte?.hote || '';
}

// tf : t pour un texte ecrit pour Outlook. Quand le compte affiche est une
// boite IMAP generique, la variante « cle.imap » le remplace si elle existe :
// rien n'y est dit d'Outlook ni de ses delais.
export function tf(cle, params) {
  if (courant.fournisseur === 'imap' && textes.fr[cle + '.imap'] !== undefined) return t(cle + '.imap', params);
  return t(cle, params);
}
