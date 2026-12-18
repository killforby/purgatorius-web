// Ce qu'une application des expediteurs bloques a fait, en une phrase (avis
// de la carte et ecran Newsletters). texteErreur(code, detail) : le texte
// d'une erreur du compte.
import { t } from './i18n.js';
import { fmtNombre } from './format.js';

export function texteBlocages(r, texteErreur) {
  if (r.code) return t('blocages.echec', { message: texteErreur(r.code, r.detail) });
  if (r.enAttente) return t('blocages.avisAttente', { n: fmtNombre(r.enAttente) });
  const restes = r.refuses ? ' ' + t(r.refuses > 1 ? 'blocages.refuses' : 'blocages.refuses1', { n: fmtNombre(r.refuses) }) : '';
  if (!r.deplaces) return restes.trim();
  if (restes) return t(r.deplaces > 1 ? 'blocages.faitPartiel' : 'blocages.faitPartiel1', { n: fmtNombre(r.deplaces) }) + '.' + restes;
  if (r.expediteurs) return t(r.deplaces === 1 ? 'blocages.fait1' : r.expediteurs === 1 ? 'blocages.faitUn' : 'blocages.fait', { n: fmtNombre(r.deplaces), e: fmtNombre(r.expediteurs) });
  return t(r.deplaces > 1 ? 'blocages.faitPartiel' : 'blocages.faitPartiel1', { n: fmtNombre(r.deplaces) });
}

// horsCorbeille : action d'ecriture qui n'est pas une operation de corbeille
// (son avancement et sa fin ne s'affichent pas comme tels).
export function horsCorbeille(action) { return action === 'indesirables' || action === 'blocage' || action === 'vidage_indesirables'; }
