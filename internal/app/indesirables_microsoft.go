package app

// Vider le courrier indesirable d'une boite Outlook : suppression definitive
// de tout ce que la derniere synchro a vu dans le dossier que le serveur
// designe comme courrier indesirable (attribut \Junk) et ses sous-dossiers.
// Meme deroulement que le vidage de la corbeille (ecrireOutlook) : une
// confirmation a l'ecran, le nombre confirme transmis, chaque message
// verifie aupres du serveur avant la premiere suppression.

import (
	"context"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/synchro"
)

// expediteursVidage borne la liste des expediteurs montres avant de vider le
// courrier indesirable.
const expediteursVidage = 8

// ExpediteurIndesirable : un expediteur de messages du courrier indesirable.
type ExpediteurIndesirable struct {
	// Adresse : "" pour les messages sans expediteur lisible.
	Adresse  string `json:"adresse"`
	Nom      string `json:"nom"`
	Messages int    `json:"messages"`
	Taille   int64  `json:"taille"`
	// Bloque : expediteur bloque par la personne (ses messages sont arrives
	// la par Purgatorius, pas par le filtre d'Outlook).
	Bloque bool `json:"bloque"`
}

// ApercuVidageIndesirables : ce que « Vider les indesirables » supprimerait,
// selon la derniere synchro.
type ApercuVidageIndesirables struct {
	Nombre int   `json:"nombre"`
	Taille int64 `json:"taille"`
	// Expediteurs : ceux qui ont le plus de messages dans le dossier
	// (expediteursVidage au plus) ; Autres compte ceux qui depassent.
	Expediteurs []ExpediteurIndesirable `json:"expediteurs"`
	Autres      int                     `json:"autres"`
}

// ApercuVidageIndesirablesOutlook lit l'apercu dans le cache du compte, sans
// contacter le serveur.
func (a *App) ApercuVidageIndesirablesOutlook(id string) (ApercuVidageIndesirables, error) {
	return a.apercuVidage(id, cache.RoleIndesirables)
}

// ApercuVidageCorbeilleOutlook : le meme apercu pour la corbeille de la
// boite, ce que « Vider la corbeille » (ViderCorbeilleOutlook) supprimerait.
func (a *App) ApercuVidageCorbeilleOutlook(id string) (ApercuVidageIndesirables, error) {
	return a.apercuVidage(id, cache.RoleCorbeille)
}

// apercuVidage : nombre, taille et principaux expediteurs des messages des
// dossiers d'un role (corbeille ou courrier indesirable), d'apres le cache.
func (a *App) apercuVidage(id, role string) (ApercuVidageIndesirables, error) {
	ap := ApercuVidageIndesirables{Expediteurs: []ExpediteurIndesirable{}}
	if _, err := compteOutlook(id); err != nil {
		return ap, err
	}
	c, err := a.lecteur(id)
	if err != nil {
		return ap, err
	}
	contenu, err := c.ContenuDuRole(role)
	if err != nil {
		return ap, err
	}
	for _, l := range contenu {
		ap.Nombre += l.Nombre
		ap.Taille += l.Taille
	}
	expediteurs, autres, err := c.ExpediteursDuRole(role, expediteursVidage)
	if err != nil {
		return ap, err
	}
	for _, e := range expediteurs {
		ap.Expediteurs = append(ap.Expediteurs, ExpediteurIndesirable{Adresse: e.Adresse, Nom: e.Nom, Messages: e.Messages, Taille: e.Taille, Bloque: e.Bloque})
	}
	ap.Autres = autres
	return ap, nil
}

// ViderIndesirablesOutlook supprime definitivement les messages du courrier
// indesirable de la boite que la derniere synchro a vus, au nombre de attendu
// (sinon rien n'est supprime, code « ecart »). Resultat : Deplaces compte les
// messages supprimes. Aucun retour en arriere : rien n'est garde nulle part.
func (a *App) ViderIndesirablesOutlook(id string, attendu int) ResultatCorbeille {
	if attendu <= 0 {
		// Jamais de vidage sans le nombre que la personne a confirme.
		return ResultatCorbeille{Code: "ecart"}
	}
	return a.ecrireOutlook(id, attendu, actionVidageIndesirables, func(ctx context.Context, cc *cache.Cache, opt synchro.OptionsDossiers, rappel func(string, int, int)) (synchro.BilanCorbeille, error) {
		return synchro.ViderIndesirablesDossiers(ctx, cc, opt, attendu, rappel)
	})
}
