package app

// Historique des actions et reglages de l'ecran Administration.
//
// L'historique note chaque ecriture dans une boite et chaque demande envoyee
// a un site (voir le paquet historique). Une action est notee meme quand
// l'ecran qui l'a lancee est ferme ; ne pas arriver a la noter n'empeche
// jamais l'action.

import (
	"errors"
	"log"
	"time"

	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/historique"
)

const (
	// historiqueAffiche borne les lignes rendues a l'ecran (les plus
	// recentes) ; les totaux portent sur tout le journal.
	historiqueAffiche = 1000
	// elagageTousLes : le journal est elague toutes les tant d'actions notees
	// (et au demarrage, et quand la duree de conservation change).
	elagageTousLes = 25
)

// reglages : les reglages a appliquer (les defauts si le registre ne se lit
// pas).
func reglages() comptes.Reglages {
	r, err := comptes.Lire()
	if err != nil {
		return comptes.Reglages{}.Effectifs()
	}
	return r.Reglages.Effectifs()
}

// DefinirReglages enregistre les reglages de l'ecran Administration et rend
// ceux qui s'appliquent : une valeur hors des choix proposes vaut son defaut.
func (a *App) DefinirReglages(voulu comptes.Reglages) (comptes.Reglages, error) {
	e := voulu.Effectifs()
	if _, err := comptes.Modifier(func(r *comptes.Registre) error { r.Reglages = e; return nil }); err != nil {
		return reglages(), err
	}
	// La duree de conservation a pu raccourcir.
	a.elaguerHistorique()
	return e, nil
}

// noter ajoute une action a l'historique, datee de maintenant.
func (a *App) noter(e historique.Entree) {
	if e.Date == 0 {
		e.Date = time.Now().Unix()
	}
	if _, vue := comptes.ParentRebut(e.Compte); vue || e.Nom == "" {
		if r, err := comptes.Lire(); err == nil {
			if c, ok := r.Vue(e.Compte); ok {
				// Ce qui est fait dans le spam ou la corbeille d'un compte
				// Gmail (sa vue, gmail_rebut.go) est note au compte lui-meme.
				if c.Rebut {
					e.Compte = c.Parent
				}
				if e.Nom == "" {
					e.Nom = c.Nom
				}
			}
		}
	}
	if err := historique.Ajouter(e); err != nil {
		// Ni adresse ni detail dans le journal de l'application.
		log.Printf("historique : action %s non notee (%v)", e.Action, err)
		return
	}
	a.mu.Lock()
	a.notees++
	elaguer := a.notees%elagageTousLes == 0
	a.mu.Unlock()
	if elaguer {
		a.elaguerHistorique()
	}
}

// noterEcriture note une ecriture dans la boite d'apres son resultat. Rien
// n'est note quand rien n'a ete tente : nombre affiche depasse (« ecart »),
// compte occupe, rien a faire.
func (a *App) noterEcriture(id, action, mode string, res ResultatCorbeille, qui string) {
	laisses := res.Refuses + res.Ambigus
	if res.Deplaces == 0 && laisses == 0 && (res.Code == "" || res.Code == "ecart" || res.Code == "en_cours") {
		return
	}
	e := historique.Entree{Compte: id, Action: action, Mode: mode, Nombre: res.Deplaces, Taille: res.Taille, Laisses: laisses, Code: res.Code, Qui: qui}
	switch {
	case res.Deplaces == 0:
		e.Issue = historique.Echec
	case res.Code != "" || laisses > 0:
		e.Issue = historique.Partiel
	default:
		e.Issue = historique.Fait
	}
	a.noter(e)
}

// noterDemarche note une demande de desinscription ou la visite d'un lien :
// faite, ou en echec avec son code.
func (a *App) noterDemarche(id, action, qui string, ok bool, code string) {
	e := historique.Entree{Compte: id, Action: action, Mode: historique.Manuel, Issue: historique.Fait, Qui: qui}
	if !ok {
		e.Issue, e.Code = historique.Echec, code
	}
	a.noter(e)
}

// elaguerHistorique applique la duree de conservation reglee et la borne du
// journal.
func (a *App) elaguerHistorique() {
	var limite int64
	if jours := reglages().HistoriqueJours; jours > 0 {
		limite = time.Now().AddDate(0, 0, -jours).Unix()
	}
	if n, err := historique.Elaguer(limite, historique.LignesMax); err != nil {
		log.Printf("historique : elagage impossible (%v)", err)
	} else if n > 0 {
		log.Printf("historique : %d lignes anciennes retirees", n)
	}
}

// reprendreHistorique recopie dans l'historique, une seule fois, le journal
// des blocages que chaque boite Outlook tenait avant lui (date, expediteur,
// nombre de messages ; l'historique se relit par date, l'ordre de recopie
// n'importe pas). Si un journal ne se lit pas, rien n'est recopie : la
// reprise sera retentee au prochain demarrage, sans doublon.
func (a *App) reprendreHistorique() {
	r, err := comptes.Lire()
	if err != nil || r.HistoriqueRepris {
		return
	}
	var lignes []historique.Entree
	for _, c := range r.Comptes {
		if c.Fournisseur() != comptes.FournisseurMicrosoft {
			continue
		}
		cc, err := a.lecteur(c.ID)
		if err != nil {
			log.Printf("historique : reprise remise, cache de %s illisible (%v)", c.ID, err)
			return
		}
		journal, err := cc.JournalBlocages(-1)
		if err != nil {
			log.Printf("historique : reprise remise, journal de %s illisible (%v)", c.ID, err)
			return
		}
		for _, j := range journal {
			lignes = append(lignes, historique.Entree{Date: j.Date, Compte: c.ID, Nom: c.Nom, Action: historique.BlocageDeplace, Nombre: j.Nombre, Issue: historique.Fait, Qui: j.Adresse})
		}
	}
	for _, e := range lignes {
		if err := historique.Ajouter(e); err != nil {
			log.Printf("historique : reprise interrompue (%v)", err)
			return
		}
	}
	if _, err := comptes.Modifier(func(r *comptes.Registre) error { r.HistoriqueRepris = true; return nil }); err != nil {
		log.Printf("historique : reprise non marquee (%v)", err)
		return
	}
	if len(lignes) > 0 {
		log.Printf("historique : %d lignes reprises du journal des blocages", len(lignes))
	}
}

// entretenirHistorique : au demarrage, la reprise puis l'elagage.
func (a *App) entretenirHistorique() {
	a.reprendreHistorique()
	a.elaguerHistorique()
}

// CompteHistorique : un compte present dans l'historique.
type CompteHistorique struct {
	ID  string `json:"id"`
	Nom string `json:"nom"`
}

// VueHistorique : l'historique des actions, pour l'ecran Administration.
type VueHistorique struct {
	// Lignes : les actions, de la plus recente a la plus ancienne
	// (historiqueAffiche au plus).
	Lignes []historique.Entree `json:"lignes"`
	// Total : nombre d'actions du journal.
	Total int `json:"total"`
	// Supprimes et Liberes : messages supprimes pour de bon (corbeille et
	// courrier indesirable vides) et leur taille, sur tout le journal.
	Supprimes int   `json:"supprimes"`
	Liberes   int64 `json:"liberes"`
	// Comptes : ceux qui ont des actions au journal.
	Comptes []CompteHistorique `json:"comptes"`
	// Conservation : duree de conservation reglee, en jours (-1 : toujours) ;
	// LignesMax : borne du journal.
	Conservation int `json:"conservation"`
	LignesMax    int `json:"lignesMax"`
}

// Historique rend l'historique des actions de tous les comptes.
func (a *App) Historique() (VueHistorique, error) {
	v := VueHistorique{Lignes: []historique.Entree{}, Comptes: []CompteHistorique{}, Conservation: reglages().HistoriqueJours, LignesMax: historique.LignesMax}
	lignes, err := historique.Lire()
	if err != nil {
		return v, errors.New("historique illisible : " + err.Error())
	}
	// Le nom actuel du compte, s'il existe encore ; sinon celui note.
	noms := map[string]string{}
	if r, err := comptes.Lire(); err == nil {
		for _, c := range r.Comptes {
			noms[c.ID] = c.Nom
		}
	}
	vus := map[string]bool{}
	for i := range lignes {
		e := &lignes[i]
		if n, ok := noms[e.Compte]; ok {
			e.Nom = n
		}
		if e.Definitive() {
			v.Supprimes += e.Nombre
			v.Liberes += e.Taille
		}
		if !vus[e.Compte] {
			vus[e.Compte] = true
			v.Comptes = append(v.Comptes, CompteHistorique{ID: e.Compte, Nom: e.Nom})
		}
	}
	v.Total = len(lignes)
	if len(lignes) > historiqueAffiche {
		lignes = lignes[:historiqueAffiche]
	}
	v.Lignes = append(v.Lignes, lignes...)
	return v, nil
}
