// Vue « spam et corbeille » d'un compte Gmail. Gmail ne range ni son spam ni
// sa corbeille dans « Tous les messages » : l'application les lit a part,
// sous un identifiant derive de celui du compte (comptes.IDRebut cote Go),
// comme une petite boite a dossiers en lecture seule. Ici, ce que l'ecran en
// retient : la vue est-elle ouverte, et sur lequel des deux dossiers.
import { reactive } from 'vue';

export const vueGmail = reactive({
  // '' : la carte du compte ; 'indesirables' (spam) ou 'corbeille' : la vue,
  // ouverte sur ce dossier.
  role: '',
  // Libelle a remettre en filtre au retour sur la carte du compte (clic sur
  // un libelle depuis la vue) ; '' pour « Tous les messages ».
  libelleSuivant: '',
  // Fenetre de vidage a ouvrir en arrivant dans la vue ('' : aucune ;
  // 'indesirables' ou 'corbeille').
  vidageSuivant: '',
  // Noms sur le serveur des deux dossiers de la vue ({ nom: role }), pour les
  // afficher « Spam » et « Corbeille » quelle que soit la langue de la boite.
  noms: {},
});

// compteRebut : le compte a montrer a la carte quand la vue est ouverte. Il
// n'existe que pour l'affichage (l'application ne l'enregistre nulle part) :
// une boite IMAP en lecture seule, sur le serveur de Gmail.
export function compteRebut(compte) {
  return { ...compte, id: compte.id + '-rebut', fournisseur: 'imap', hote: 'imap.gmail.com', lectureSeule: true, rebut: true, parent: compte.id };
}

// Nom affiche d'un des deux dossiers de la vue ('' pour tout autre nom).
export function roleRebut(nom) {
  return vueGmail.noms[nom] || '';
}

// noterRebut : retient les noms des deux dossiers d'apres l'etat rendu par
// l'application (RebutGmail).
export function noterRebut(etat) {
  const noms = {};
  if (etat?.indesirables?.dossier) noms[etat.indesirables.dossier] = 'indesirables';
  if (etat?.corbeille?.dossier) noms[etat.corbeille.dossier] = 'corbeille';
  vueGmail.noms = noms;
}
