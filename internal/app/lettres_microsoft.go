package app

// Ecran « Newsletters » d'une boite Outlook : les plus gros expediteurs, ce
// que chacun propose pour s'en desabonner, et le suivi des demandes faites
// depuis l'application. L'analyse lit un message par expediteur, en lecture
// seule, et son resultat est garde (cache.Lettres). Au moment d'agir, le
// message de l'expediteur est relu : l'adresse d'une demande n'est jamais
// gardee sur le disque ni rendue a l'interface.

import (
	"strconv"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/synchro"
)

const (
	// lettresMax : expediteurs montres par l'ecran, les plus gros d'abord,
	// par defaut (le reglage comptes.Reglages.LettresMax le remplace).
	lettresMax = comptes.LettresMaxDefaut
	// delaiAnalyse borne la lecture de ce que proposent lettresMax
	// expediteurs.
	delaiAnalyse = 3 * time.Minute
	// metaAnalyse : date de la derniere analyse complete (secondes Unix).
	metaAnalyse = "lettres_analyse"
)

// EtatLettres : ce que montre l'ecran, d'apres le cache.
type EtatLettres struct {
	Lignes []cache.Lettre `json:"lignes"`
	// AnalyseLe : date de la derniere analyse, secondes Unix (0 : jamais).
	AnalyseLe int64 `json:"analyseLe"`
	// Lot : nombre d'expediteurs traites par appel de
	// SeDesinscrireLettresOutlook.
	Lot int `json:"lot"`
}

// LettresOutlook rend les lettresMax plus gros expediteurs du compte et ce
// qu'on sait d'eux, sans contacter le serveur.
func (a *App) LettresOutlook(id string) (EtatLettres, error) {
	e := EtatLettres{Lignes: []cache.Lettre{}, Lot: expediteursMax}
	compte, err := compteALettres(id)
	if err != nil {
		return e, err
	}
	c, err := a.lecteur(id)
	if err != nil {
		return e, err
	}
	if e.Lignes, err = c.Lettres(reglages().LettresMax, compte.Adresse); err != nil {
		return e, err
	}
	if v, err := c.Meta(metaAnalyse); err == nil {
		e.AnalyseLe, _ = strconv.ParseInt(v, 10, 64)
	}
	return e, nil
}

// ResultatAnalyse : issue d'AnalyserLettresOutlook.
type ResultatAnalyse struct {
	OK     bool   `json:"ok"`
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Lus : expediteurs dont l'offre a ete lue.
	Lus int `json:"lus"`
}

// choisirNommes : les expediteurs adresses, pour preparerDesinscription.
func choisirNommes(adresses []string) func(*cache.Cache, comptes.Compte) ([]cache.ExpediteurChoisi, int, error) {
	return func(cc *cache.Cache, compte comptes.Compte) ([]cache.ExpediteurChoisi, int, error) {
		l, err := cc.ExpediteursNommes(adresses, compte.Adresse)
		return l, 0, err
	}
}

// AnalyserLettresOutlook lit ce que proposent les lettresMax plus gros
// expediteurs du compte pour s'en desabonner (lecture seule : un message par
// expediteur), et le garde pour LettresOutlook. Rien n'est envoye a
// personne.
func (a *App) AnalyserLettresOutlook(id string) ResultatAnalyse {
	// Le delai suit le nombre d'expediteurs a lire.
	max := reglages().LettresMax
	delai := delaiAnalyse * time.Duration(max) / lettresMax
	if delai < delaiAnalyse {
		delai = delaiAnalyse
	}
	p := a.preparerDesinscription(id, delai, false, func(cc *cache.Cache, compte comptes.Compte) ([]cache.ExpediteurChoisi, int, error) {
		lettres, err := cc.Lettres(max, compte.Adresse)
		if err != nil {
			return nil, 0, err
		}
		adresses := make([]string, len(lettres))
		for i, l := range lettres {
			adresses[i] = l.Adresse
		}
		l, err := cc.ExpediteursNommes(adresses, compte.Adresse)
		return l, 0, err
	})
	if !p.OK {
		return ResultatAnalyse{Code: p.Code, Detail: p.Detail}
	}
	if c, err := a.lecteur(id); err == nil {
		if err := c.EcrireMeta(metaAnalyse, strconv.FormatInt(time.Now().Unix(), 10)); err != nil {
			return ResultatAnalyse{Code: synchro.ErreurAutre, Detail: err.Error()}
		}
	}
	return ResultatAnalyse{OK: true, Lus: len(p.Lignes)}
}

// SeDesinscrireLettresOutlook relit le message le plus recent de chaque
// expediteur nomme (expediteursMax au plus par appel : les suivants sont
// laisses), puis envoie la demande « en un clic » a ceux qui la proposent.
// Codes propres a cet appel : "lecture" (la boite n'a pas pu etre lue, Detail
// porte le code de l'erreur : rien n'a ete envoye) et "change" (l'expediteur
// ne propose pas, ou plus, la desinscription en un clic).
func (a *App) SeDesinscrireLettresOutlook(id string, expediteurs []string) []ResultatDesinscription {
	// Adresses comme le cache les range, sans doublon.
	vus := map[string]bool{}
	nettes := make([]string, 0, len(expediteurs))
	for _, e := range expediteurs {
		if e = comptes.NormaliserAdresse(e); e != "" && !vus[e] {
			vus[e] = true
			nettes = append(nettes, e)
		}
	}
	expediteurs = nettes
	if len(expediteurs) > expediteursMax {
		expediteurs = expediteurs[:expediteursMax]
	}
	p := a.preparerDesinscription(id, delaiDesinscription, true, choisirNommes(expediteurs))
	if !p.OK {
		out := make([]ResultatDesinscription, len(expediteurs))
		for i, e := range expediteurs {
			out[i] = ResultatDesinscription{Expediteur: e, Code: "lecture", Detail: p.Code}
		}
		return out
	}
	out := a.SeDesinscrireOutlook(id, expediteurs)
	for i := range out {
		if out[i].Code == "inconnu" {
			out[i].Code = "change"
		}
	}
	return out
}

// OuvrirLienLettreOutlook relit le message le plus recent de l'expediteur,
// puis visite son lien de desinscription (voir
// OuvrirLienDesinscriptionOutlook). Codes propres a cet appel : "lecture" et
// "change", comme SeDesinscrireLettresOutlook.
func (a *App) OuvrirLienLettreOutlook(id, expediteur string) ResultatOuverture {
	expediteur = comptes.NormaliserAdresse(expediteur)
	p := a.preparerDesinscription(id, delaiDesinscription, true, choisirNommes([]string{expediteur}))
	if !p.OK {
		return ResultatOuverture{Expediteur: expediteur, Code: "lecture", Detail: p.Code}
	}
	r := a.OuvrirLienDesinscriptionOutlook(id, expediteur)
	if r.Code == "inconnu" {
		r.Code = "change"
	}
	return r
}
