// Ce que l'interface propose selon le fournisseur du compte ('gmail',
// 'microsoft' ou 'imap' : boite IMAP generique, Orange, Free, Infomaniak...).
import { reactive } from 'vue';
import { t } from './i18n.js';
import { textes } from './locales.js';

// Boite lue dossier par dossier (Outlook, IMAP generique) : axe « Dossier »,
// liste des dossiers. L'apercu d'un message, la recherche dans le texte et le
// signalement a Signal Spam ne font que lire : ils sont proposes a toute
// boite, Gmail comprise.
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

// Mise en indesirables et expediteurs bloques : boite a dossiers ou l'on
// ecrit, ou boite Gmail (vers son spam ; comme l'application :
// blocagesOuverts). Pas la vue « spam et corbeille » d'un compte Gmail : ce
// qui s'y trouve y est deja.
export function aIndesirables(compte) {
  return (compte?.fournisseur === 'gmail' && !compte?.rebut) || ecritOutlook(compte);
}

// Desinscription et ecran Newsletters : ils ne font que lire la boite et
// ecrire au site de l'expediteur. Boite Gmail, ou boite a dossiers ou les
// ecritures sont ouvertes (comme l'application : desinscriptionOuverte).
export function aDesinscription(compte) {
  return compte?.fournisseur === 'gmail' || ecritOutlook(compte);
}

// Le compte affiche (un seul a la fois), pour les composants qui ne recoivent
// que son identifiant : de quoi choisir leurs textes.
// rebut : c'est la vue « spam et corbeille » d'un compte Gmail (vueGmail.js),
// une boite a dossiers sur le serveur de Gmail.
export const courant = reactive({ fournisseur: 'gmail', hote: '', rebut: false });
export function definirCourant(compte) {
  courant.fournisseur = compte?.fournisseur || 'gmail';
  courant.hote = compte?.hote || '';
  courant.rebut = !!compte?.rebut;
}

// tf : t pour un texte ecrit pour Outlook. Quand le compte affiche est une
// boite IMAP generique, la variante « cle.imap » le remplace si elle existe :
// rien n'y est dit d'Outlook ni de ses delais. Pour une boite Gmail, la
// variante « cle.gmail » si elle existe, sinon celle des boites IMAP.
export function tf(cle, params) {
  // La vue « spam et corbeille » d'un compte Gmail parle comme Gmail.
  const f = courant.rebut ? 'gmail' : courant.fournisseur;
  if (f === 'gmail' && textes.fr[cle + '.gmail'] !== undefined) return t(cle + '.gmail', params);
  if ((f === 'imap' || f === 'gmail') && textes.fr[cle + '.imap'] !== undefined) return t(cle + '.imap', params);
  return t(cle, params);
}
