import { t } from './i18n.js';
import { courant } from './fournisseurs.js';
import { roleRebut } from './vueGmail.js';
import { fmtTaille } from './format.js';

export const AXES = ['domaine', 'expediteur', 'destinataire', 'titre', 'boite', 'categorie', 'annee', 'mois', 'tranche'];

// Axes proposes pour un compte : les categories sont celles de Gmail, les
// dossiers ceux d'une boite Outlook ou IMAP generique (un message y est dans
// un seul dossier).
export function axesPour(fournisseur) {
  return fournisseur === 'microsoft' || fournisseur === 'imap' ? AXES.map((a) => (a === 'categorie' ? 'dossier' : a)) : AXES;
}

// Dossiers par defaut d'Outlook.com : IMAP les nomme toujours en anglais,
// quelle que soit la langue de la boite. Les autres dossiers gardent leur nom.
const DOSSIERS_OUTLOOK = { inbox: 'reception', sent: 'envoyes', drafts: 'brouillons', deleted: 'corbeille', junk: 'indesirables', archive: 'archive', outbox: 'sortie' };

// Noms en plus pour une boite IMAP generique : « Trash » y est le nom courant
// de la corbeille (chez Outlook, c'est « Deleted »).
const DOSSIERS_IMAP = { trash: 'corbeille' };

export function roleDossier(nom) {
  const n = String(nom || '').toLowerCase();
  return DOSSIERS_OUTLOOK[n] || (courant.fournisseur === 'imap' && DOSSIERS_IMAP[n]) || '';
}

export function libelleDossier(nom) {
  // Vue « spam et corbeille » d'un compte Gmail : ses deux dossiers, que le
  // serveur nomme dans la langue de la boite (« [Gmail]/Corbeille »).
  const rebut = roleRebut(nom);
  if (rebut) return t('rebut.' + rebut);
  const role = roleDossier(nom);
  return role ? t('ms.role.' + role) : nom;
}

// Libelles de Gmail : ceux du systeme que la liste du flanc propose ont un
// nom traduit ; ceux de l'utilisateur gardent le leur. LIBELLE_SANS : valeur
// du filtre « sans libelle » (cache.LibelleSans).
export const LIBELLE_SANS = '\\Sans';
const LIBELLES_GMAIL = { '\\Inbox': 'reception', '\\Sent': 'envoyes', '\\Draft': 'brouillons', '\\Starred': 'suivis', '\\Important': 'importants', [LIBELLE_SANS]: 'sans' };
export function libelleGmail(nom) {
  const cle = LIBELLES_GMAIL[nom];
  return cle ? t('libelles.' + cle) : nom;
}

// Libelle affiche d'une valeur d'axe.
export function libelleValeur(axe, noeud) {
  if (noeud.autres) return t('carte.autres', { n: noeud.autres });
  if (axe === 'categorie') return t('categorie.' + noeud.cle);
  if (axe === 'tranche') return t('tranche.' + noeud.cle);
  if (axe === 'boite') return t('boite.' + noeud.cle);
  if (axe === 'dossier' && noeud.cle) return libelleDossier(noeud.cle);
  if (axe === 'destinataire' && !noeud.cle) return t('carte.sansDestinataire');
  return noeud.libelle || noeud.cle;
}

export function valeurMetrique(noeud, metrique) {
  return metrique === 'nombre' ? noeud.nombre : noeud.taille;
}

export { fmtTaille };

// Surface minimale d'un bloc a l'ecran (px2) : en dessous, il rejoint « Autres ».
// Environ 14 x 14 px : visible et cliquable, sans libelle.
export const AIRE_MIN = 196;

// regrouper : garde les blocs assez grands pour la surface de la carte et
// rassemble les autres (et l'eventuel reste renvoye par le backend) en un
// bloc « Autres », dont la liste d'exclusion permet d'y entrer.
export function regrouper(niveau, aire, metrique) {
  if (!niveau || niveau.axe === 'message' || !aire) return niveau;
  const total = metrique === 'nombre' ? niveau.nombre : niveau.taille;
  if (!total) return niveau;
  const garder = [];
  const reste = { cle: '\u0000autres', libelle: '', domaine: '', nombre: 0, taille: 0, autres: 0, exclure: [] };
  for (const n of niveau.noeuds) {
    if (n.autres) { reste.nombre += n.nombre; reste.taille += n.taille; reste.autres += n.autres; continue; }
    const v = metrique === 'nombre' ? n.nombre : n.taille;
    if (garder.length < 12 || (v / total) * aire >= AIRE_MIN) garder.push(n);
    else { reste.nombre += n.nombre; reste.taille += n.taille; reste.autres += 1; }
  }
  if (!reste.autres) return niveau;
  reste.exclure = garder.map((n) => n.cle);
  return { ...niveau, noeuds: [...garder, reste] };
}
