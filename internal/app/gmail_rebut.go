package app

import (
	"errors"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/microsoft"
	"github.com/louis49/purgatorius/internal/secrets"
)

// Spam et corbeille d'un compte Gmail. Gmail ne les range pas dans « Tous les
// messages » : la synchro d'origine ne les voit donc pas. Ils se lisent a
// part, dans la vue « spam et corbeille » du compte (comptes.Registre.Vue) :
// une petite boite a dossiers, sur le serveur de Gmail, limitee aux deux
// dossiers que le serveur designe lui-meme (\Junk et \Trash), avec le mot de
// passe d'application du compte, et en lecture seule. Elle a son propre
// cache, sous l'identifiant de la vue : tout ce qui lit une boite a dossiers
// (carte, liste, apercu, recherche dans le texte, signalement) s'y applique
// tel quel, et le cache du compte Gmail n'est pas touche. Sa synchro suit
// celle du compte.

// classerRebut ne garde, des dossiers du serveur, que son spam et sa
// corbeille : ceux qu'il designe par \Junk et \Trash, jamais un dossier
// reconnu a son nom.
func classerRebut(dossiers []imap.Dossier) []microsoft.Dossier {
	var gardes []imap.Dossier
	for _, d := range dossiers {
		if r := microsoft.RoleSpecial(d); r == microsoft.RoleIndesirables || r == microsoft.RoleCorbeille {
			gardes = append(gardes, d)
		}
	}
	return microsoft.ClasserAvec(gardes, func(d imap.Dossier, _ map[string]string, _ map[string]bool) (string, bool) {
		return microsoft.RoleSpecial(d), false
	})
}

// cleBoite : la cle du coffre sous laquelle est range le mot de passe de la
// boite du compte. La vue « spam et corbeille » d'un compte Gmail n'en a pas a
// elle : c'est le mot de passe d'application du compte, range sous
// l'identifiant du compte.
func cleBoite(c comptes.Compte) secrets.Cle {
	if c.Rebut {
		return secrets.Cle{ID: c.Parent, Adresse: c.Adresse}
	}
	return secrets.Cle{ID: c.ID, Adresse: c.Adresse}
}

// motDePasseBoite lit au coffre le mot de passe de la boite du compte.
func motDePasseBoite(c comptes.Compte) (string, error) {
	return secrets.Lire(cleBoite(c))
}

// LigneRebut : le spam ou la corbeille d'un compte Gmail, tels que la derniere
// synchro les a lus. Dossier : son nom sur le serveur ("" si le serveur ne le
// montre pas, ou avant la premiere synchro).
type LigneRebut struct {
	Dossier string `json:"dossier"`
	Nombre  int    `json:"nombre"`
	Taille  int64  `json:"taille"`
}

// EtatRebut : la vue « spam et corbeille » d'un compte Gmail.
type EtatRebut struct {
	// Vue : l'identifiant a passer aux lectures (Carte, IndexListe,
	// DossiersOutlook, ApercuMessageOutlook, LancerSynchro...) pour cette vue.
	Vue string `json:"vue"`
	// Synchronise : les deux dossiers ont deja ete lus au moins une fois.
	Synchronise  bool       `json:"synchronise"`
	Indesirables LigneRebut `json:"indesirables"`
	Corbeille    LigneRebut `json:"corbeille"`
}

// RebutGmail rend la vue « spam et corbeille » du compte Gmail id et ce que
// la derniere synchro y a lu, sans connexion. Erreur pour un compte qui n'est
// pas un compte Gmail.
func (a *App) RebutGmail(id string) (EtatRebut, error) {
	r, err := comptes.Lire()
	if err != nil {
		return EtatRebut{}, err
	}
	compte, ok := r.Compte(id)
	if !ok || compte.Fournisseur() != comptes.FournisseurGmail {
		return EtatRebut{}, errors.New("compte Gmail inconnu")
	}
	e := EtatRebut{Vue: comptes.IDRebut(id)}
	c, err := a.lecteur(e.Vue)
	if err != nil {
		return e, err
	}
	lignes, err := c.ListeDossiers("", "", cache.Mots{})
	if err != nil {
		return e, err
	}
	e.Synchronise = len(lignes) > 0
	for _, l := range lignes {
		var cible *LigneRebut
		switch l.Role {
		case microsoft.RoleIndesirables:
			cible = &e.Indesirables
		case microsoft.RoleCorbeille:
			cible = &e.Corbeille
		default:
			continue
		}
		// Le dossier lui-meme porte le nom le plus court ; d'eventuels
		// sous-dossiers comptent avec lui.
		if cible.Dossier == "" || len(l.Dossier) < len(cible.Dossier) {
			cible.Dossier = l.Dossier
		}
		cible.Nombre += l.Nombre
		cible.Taille += l.Taille
	}
	return e, nil
}

// suiteRebut : la synchro d'un compte Gmail est suivie de celle de sa vue
// « spam et corbeille ». Variable pour les tests, qui suivent le plus souvent
// les synchros une a une.
var suiteRebut = true

// synchroniserRebut lance, apres la synchro d'un compte Gmail, celle de sa vue
// « spam et corbeille ». Un echec n'est que journalise par la synchro
// elle-meme : la carte du compte ne depend pas de ces deux dossiers.
func (a *App) synchroniserRebut(id string) {
	if a.contexte().Err() != nil {
		return
	}
	_ = a.LancerSynchro(comptes.IDRebut(id))
}
