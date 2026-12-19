package app

// Ecritures dans une boite Outlook, lancees depuis la revue du Purgatoire :
// la mise a la corbeille des dossiers coches et le vidage de la corbeille.
// Meme deroulement que MettreALaCorbeille (Gmail) : la synchro du compte est
// arretee avant et refusee pendant, l'avancement est emis (EvCorbeille), la
// fin aussi (EvCorbeilleFin). Une synchro repart ensuite : elle retrouve dans
// la corbeille les messages deplaces.

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/historique"
	"github.com/louis49/purgatorius/internal/synchro"
)

// LigneCorbeilleMS : ce que le Purgatoire contient dans un dossier.
type LigneCorbeilleMS struct {
	Dossier string `json:"dossier"`
	Role    string `json:"role"`
	Nombre  int    `json:"nombre"`
	Taille  int64  `json:"taille"`
	// Deplacable : ces messages peuvent partir a la corbeille. Faux pour la
	// corbeille elle-meme (ils y sont deja) et pour la boite d'envoi.
	Deplacable bool `json:"deplacable"`
}

// ApercuCorbeilleMS : la revue d'une boite Outlook avant d'ecrire dedans. Le
// Purgatoire dossier par dossier (une case a cocher par ligne), et ce que la
// corbeille de la boite contient selon la derniere synchro (ce que « Vider la
// corbeille » supprimerait).
type ApercuCorbeilleMS struct {
	Lignes          []LigneCorbeilleMS `json:"lignes"`
	CorbeilleNombre int                `json:"corbeilleNombre"`
	CorbeilleTaille int64              `json:"corbeilleTaille"`
}

// ApercuCorbeilleOutlook lit l'apercu dans le cache du compte, sans contacter
// le serveur.
func (a *App) ApercuCorbeilleOutlook(id string) (ApercuCorbeilleMS, error) {
	ap := ApercuCorbeilleMS{Lignes: []LigneCorbeilleMS{}}
	c, err := a.lecteur(id)
	if err != nil {
		return ap, err
	}
	lignes, err := c.PurgatoireParDossier()
	if err != nil {
		return ap, err
	}
	for _, l := range lignes {
		ap.Lignes = append(ap.Lignes, LigneCorbeilleMS{Dossier: l.Dossier, Role: l.Role, Nombre: l.Nombre, Taille: l.Taille, Deplacable: l.Deplacable()})
	}
	contenu, err := c.ContenuDuRole(cache.RoleCorbeille)
	if err != nil {
		return ap, err
	}
	for _, l := range contenu {
		ap.CorbeilleNombre += l.Nombre
		ap.CorbeilleTaille += l.Taille
	}
	return ap, nil
}

// DossiersOutlook liste tous les dossiers de la boite avec ce que la carte en
// montre (memes filtres boite, lecture et recherche), dossiers vides compris :
// la liste du flanc, pour atteindre les dossiers trop petits pour se voir sur
// la carte.
func (a *App) DossiersOutlook(id, boite, lecture string, m cache.Mots) ([]cache.LigneDossier, error) {
	c, err := a.lecteur(id)
	if err != nil {
		return nil, err
	}
	a.joindreRecherche(id, &m)
	return c.ListeDossiers(boite, lecture, m)
}

// LibellesGmail liste les libelles d'une boite Gmail avec ce que la carte en
// montre (memes filtres boite, lecture et recherche) : la liste du flanc,
// l'equivalent pour Gmail de la liste des dossiers. Le libelle choisi se
// passe ensuite dans le filtre des requetes (cache.Mots.Libelle). Liste vide
// pour une boite qui n'est pas une boite Gmail : ses libelles ne sont que le
// reflet de ses dossiers.
func (a *App) LibellesGmail(id, boite, lecture string, m cache.Mots) ([]cache.LigneLibelle, error) {
	r, err := comptes.Lire()
	if err != nil {
		return nil, err
	}
	compte, ok := r.Compte(id)
	if !ok {
		return nil, errors.New("compte inconnu")
	}
	if compte.Fournisseur() != comptes.FournisseurGmail {
		return []cache.LigneLibelle{}, nil
	}
	c, err := a.lecteur(id)
	if err != nil {
		return nil, err
	}
	a.joindreRecherche(id, &m)
	return c.ListeLibelles(boite, lecture, m)
}

// MettreALaCorbeilleOutlook deplace vers la corbeille de la boite les
// messages du Purgatoire qui se trouvent dans les dossiers coches. attendu :
// leur nombre affiche (sinon rien ne part, code « ecart »). Rien n'est
// supprime : Outlook garde sa corbeille 30 jours.
func (a *App) MettreALaCorbeilleOutlook(id string, dossiers []string, attendu int) ResultatCorbeille {
	return a.ecrireOutlook(id, attendu, actionCorbeille, func(ctx context.Context, cc *cache.Cache, opt synchro.OptionsDossiers, rappel func(string, int, int)) (synchro.BilanCorbeille, error) {
		return synchro.MettreALaCorbeilleDossiers(ctx, cc, opt, dossiers, attendu, rappel)
	})
}

// ViderCorbeilleOutlook supprime definitivement les messages de la corbeille
// de la boite que la derniere synchro a vus, au nombre de attendu (sinon rien
// n'est supprime, code « ecart »). Resultat : Deplaces compte les messages
// supprimes.
func (a *App) ViderCorbeilleOutlook(id string, attendu int) ResultatCorbeille {
	if attendu <= 0 {
		// Jamais de vidage sans le nombre que la personne a confirme.
		return ResultatCorbeille{Code: "ecart"}
	}
	return a.ecrireOutlook(id, attendu, actionVidage, func(ctx context.Context, cc *cache.Cache, opt synchro.OptionsDossiers, rappel func(string, int, int)) (synchro.BilanCorbeille, error) {
		return synchro.ViderCorbeilleDossiers(ctx, cc, opt, attendu, rappel)
	})
}

// Ecritures dans une boite Outlook (FinCorbeille.Action).
const (
	actionCorbeille    = "corbeille"
	actionVidage       = "vidage"
	actionIndesirables = "indesirables"
	// actionBlocage : courrier indesirable, pour les messages des
	// expediteurs bloques (blocage_microsoft.go).
	actionBlocage = "blocage"
	// actionVidageIndesirables : suppression definitive du courrier
	// indesirable (indesirables_microsoft.go).
	actionVidageIndesirables = "vidage_indesirables"
)

// actionHistorique : sous quel nom chaque ecriture lancee a l'ecran est notee
// a l'historique.
var actionHistorique = map[string]string{
	actionCorbeille:          historique.Corbeille,
	actionVidage:             historique.VidageCorbeille,
	actionIndesirables:       historique.Indesirables,
	actionVidageIndesirables: historique.VidageIndesirables,
}

// ecrireOutlook : l'enveloppe commune (une seule ecriture a la fois par
// compte, avancement, fin, synchro de rattrapage).
func (a *App) ecrireOutlook(id string, attendu int, action string, lancer func(context.Context, *cache.Cache, synchro.OptionsDossiers, func(string, int, int)) (synchro.BilanCorbeille, error)) ResultatCorbeille {
	if res, refuse := refusLectureSeule(id); refuse {
		return res
	}
	a.mu.Lock()
	if err := a.verifierCompte(id); err != nil {
		a.mu.Unlock()
		return ResultatCorbeille{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	if a.corbeilles[id] != nil {
		a.mu.Unlock()
		return ResultatCorbeille{Code: "en_cours"}
	}
	a.corbeilles[id] = &ProgressionCorbeille{Compte: id, Etape: synchro.CorbeilleVerification, Total: attendu, Action: actionDeProgression(action)}
	a.mu.Unlock()
	res := a.ecritureOutlook(id, action, lancer)
	a.mu.Lock()
	delete(a.corbeilles, id)
	a.mu.Unlock()
	// Les messages des expediteurs bloques sont notes par appliquerBlocages,
	// qui sait si la personne a confirme.
	if h := actionHistorique[action]; h != "" {
		a.noterEcriture(id, h, historique.Manuel, res, "")
	}
	a.emettre(EvCorbeilleFin, FinCorbeille{Compte: id, Resultat: res, Vidage: action == actionVidage, Action: action})
	if res.Deplaces+res.Absents > 0 {
		// La boite a change : la synchro met la carte a jour (les messages
		// deplaces reapparaissent dans la corbeille).
		if err := a.LancerSynchro(id); err != nil {
			log.Printf("synchro %s apres ecriture non lancee : %v", id, err)
		}
	}
	return res
}

// actionDeProgression : l'action annoncee avec l'avancement, seulement quand
// ce n'est pas une operation de corbeille.
func actionDeProgression(action string) string {
	if action == actionIndesirables || action == actionBlocage || action == actionVidageIndesirables {
		return action
	}
	return ""
}

func (a *App) ecritureOutlook(id string, action string, lancer func(context.Context, *cache.Cache, synchro.OptionsDossiers, func(string, int, int)) (synchro.BilanCorbeille, error)) ResultatCorbeille {
	quoi := map[string]string{actionVidage: "vidage de la corbeille", actionIndesirables: "mise en indesirables", actionBlocage: "blocage (mise en indesirables)", actionVidageIndesirables: "vidage des indesirables"}[action]
	if quoi == "" {
		quoi = "corbeille"
	}
	if err := a.arreterSynchro(id, 10*time.Second); err != nil {
		return ResultatCorbeille{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	r, err := comptes.Lire()
	if err != nil {
		return ResultatCorbeille{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	// Vue : un compte enregistre, ou la vue « spam et corbeille » d'un compte
	// Gmail, a laquelle seuls ses deux vidages sont ouverts
	// (gmail_ecritures.go).
	compte, ok := r.Vue(id)
	if !ok || !(ecrituresOuvertes(compte) || vidageOuvert(compte, action)) {
		return ResultatCorbeille{Code: synchro.ErreurAutre, Detail: "compte Microsoft inconnu"}
	}
	cc, err := a.ouvrirCache(id)
	if err != nil {
		return ResultatCorbeille{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	defer cc.Fermer()

	debut := time.Now()
	opt := a.optionsEcriture(compte)
	if compte.Rebut {
		opt = a.optionsVidageRebut(compte)
	}
	b, err := lancer(a.contexte(), cc, opt, func(etape string, faits, total int) {
		p := ProgressionCorbeille{Compte: id, Etape: etape, Faits: faits, Total: total, Action: actionDeProgression(action)}
		a.mu.Lock()
		a.corbeilles[id] = &p
		a.mu.Unlock()
		a.emettre(EvCorbeille, p)
	})
	res := ResultatCorbeille{Deplaces: b.Deplaces, Taille: b.Taille, Absents: b.Absents, Ambigus: b.Ambigus, Refuses: b.Refuses}
	log.Printf("%s %s : %d faits, %d deja partis, %d differents, %d refuses, en %v", quoi, id, b.Deplaces, b.Absents, b.Ambigus, b.Refuses, time.Since(debut).Round(time.Millisecond))
	if err != nil {
		res.Detail = err.Error()
		switch {
		case errors.Is(err, synchro.ErrEcartCorbeille):
			res.Code = "ecart"
		case errors.Is(err, synchro.ErrNumerotation):
			res.Code = "numerotation"
		case errors.Is(err, synchro.ErrIndesirablesAbsent):
			res.Code = "indesirables_absent"
		case errors.Is(err, synchro.ErrCorbeilleAbsente) && compte.Fournisseur() == comptes.FournisseurMicrosoft:
			res.Code = "corbeille_absente"
		default:
			res.Code = a.codeLecture(compte, err)
		}
		log.Printf("%s %s interrompu : %s (%s)", quoi, id, res.Code, res.Detail)
	}
	return res
}
