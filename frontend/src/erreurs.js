import { t } from './i18n.js';
import { courant, tf } from './fournisseurs.js';

// Texte d'une erreur de synchro ou d'ecriture dans la boite (code et detail
// des evenements synchro:erreur et des resultats de mise a la corbeille) pour
// le compte concerne. Les boites Outlook ont leurs propres messages :
// connexion a refaire, IMAP coupe, debit limite par Microsoft.
export function texteErreurSynchro(compte, code, detail) {
  if (code === 'autre' || code === 'ms_refus') return t('erreur.' + code, { detail });
  // Spam et corbeille d'un compte Gmail (vueGmail.js) : Gmail ne montre aucun
  // des deux dossiers en IMAP, ce qui se regle dans Gmail.
  if (compte?.rebut && code === 'imap_aucun_dossier') return t('rebut.absents');
  // Boite IMAP generique : le message nomme le serveur du compte.
  if (String(code).startsWith('imap_')) return t('erreur.' + code, { detail, serveur: compte?.hote || t('imap.leServeur') });
  if (compte?.fournisseur === 'microsoft' && (code === 'reseau' || code === 'corbeille_absente')) return t('erreur.ms_' + code);
  return t('erreur.' + code);
}

// Texte d'une erreur d'une action sur des messages de la boite affichee
// (courrier indesirable, desinscription, expediteurs bloques) : boite Outlook,
// boite IMAP generique dont le message nomme le serveur, ou boite Gmail.
export function texteErreurAction(code, detail) {
  if (String(code).startsWith('signalspam_')) return texteErreurSignalSpam(code, detail);
  if (code === 'ecart') return t('actions.ecart');
  if (code === 'en_cours') return t('actions.enCours');
  if (code === 'indesirables_absent') return t('actions.indesirablesAbsent');
  if (code === 'ms_limite') return t('apercu.limite');
  if (code === 'numerotation') return tf('apercu.numerotation');
  return texteErreurSynchro(courant, code, detail);
}

// Texte d'une erreur du service Signal Spam (enregistrement des identifiants,
// signalement d'un message). detail : code HTTP d'une reponse inattendue, ou
// nombre de messages acceptes a la fois.
const CODES_SIGNAL_SPAM = ['signalspam_absent', 'signalspam_identifiants', 'signalspam_saisie', 'signalspam_reseau', 'signalspam_reponse', 'signalspam_trop'];
export function texteErreurSignalSpam(code, detail) {
  if (!CODES_SIGNAL_SPAM.includes(code)) return t('erreur.autre', { detail: detail || code || '' });
  return t('erreur.' + code, { detail: code === 'signalspam_reseau' ? '' : detail || '' });
}
