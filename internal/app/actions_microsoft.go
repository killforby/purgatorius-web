package app

// Actions sur des messages choisis dans la liste d'une boite Outlook : les
// deplacer au courrier indesirable, et se desabonner des lettres
// d'information de leurs expediteurs.

import (
	"context"
	"errors"
	"log"
	"mime"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/desinscription"
	"github.com/louis49/purgatorius/internal/historique"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/microsoft"
	"github.com/louis49/purgatorius/internal/synchro"
)

// ApercuIndesirables : ce qu'un deplacement au courrier indesirable ferait
// des messages choisis, d'apres le cache.
type ApercuIndesirables struct {
	// Nombre et Taille : messages qui seraient deplaces.
	Nombre int   `json:"nombre"`
	Taille int64 `json:"taille"`
	// Deja : messages deja au courrier indesirable. Fixes : messages de la
	// boite d'envoi, qui ne se deplacent pas.
	Deja  int `json:"deja"`
	Fixes int `json:"fixes"`
}

// ApercuIndesirablesOutlook compte, sans contacter le serveur, ce que
// MettreEnIndesirablesOutlook deplacerait parmi les messages uids.
func (a *App) ApercuIndesirablesOutlook(id string, uids []uint32) (ApercuIndesirables, error) {
	var ap ApercuIndesirables
	c, err := a.lecteur(id)
	if err != nil {
		return ap, err
	}
	dossiers, err := c.CiblesParUIDs(uids)
	if err != nil {
		return ap, err
	}
	for _, l := range dossiers {
		switch {
		case synchro.DeplacableEnIndesirables(l.Dossier.Role):
			ap.Nombre += len(l.Cibles)
			for _, x := range l.Cibles {
				ap.Taille += x.Taille
			}
		case l.Dossier.Role == microsoft.RoleIndesirables:
			ap.Deja += len(l.Cibles)
		default:
			ap.Fixes += len(l.Cibles)
		}
	}
	return ap, nil
}

// MettreEnIndesirablesOutlook deplace au courrier indesirable de la boite
// les messages uids (numeros du cache). attendu : le nombre de messages
// deplacables affiche a la confirmation (sinon rien ne part, code « ecart »).
// Meme deroulement que la mise a la corbeille : verification de chaque
// message, avancement (EvCorbeille), fin (EvCorbeilleFin, Action
// « indesirables »), synchro de rattrapage. Rien n'est supprime.
func (a *App) MettreEnIndesirablesOutlook(id string, uids []uint32, attendu int) ResultatCorbeille {
	if attendu <= 0 {
		// Jamais de deplacement sans le nombre que la personne a confirme.
		return ResultatCorbeille{Code: "ecart"}
	}
	return a.ecrireOutlook(id, attendu, actionIndesirables, func(ctx context.Context, cc *cache.Cache, opt synchro.OptionsDossiers, rappel func(string, int, int)) (synchro.BilanCorbeille, error) {
		return synchro.MettreEnIndesirablesDossiers(ctx, cc, opt, uids, attendu, rappel)
	})
}

// expediteursMax borne le nombre d'expediteurs traites en une fois.
const expediteursMax = 20

// LigneDesinscription : ce qu'un expediteur propose pour s'en desabonner.
type LigneDesinscription struct {
	Expediteur string `json:"expediteur"` // adresse
	Nom        string `json:"nom"`
	// Messages et Taille : ce que la carte montre de cet expediteur.
	Messages int   `json:"messages"`
	Taille   int64 `json:"taille"`
	// Methode : "clic" (l'application envoie la demande), "lien" (page a
	// ouvrir), "mail" (message a envoyer), "aucune" (rien de propose) ou
	// "illisible" (son dernier message n'a pas pu etre lu).
	Methode string `json:"methode"`
	// Cible : site contacte (clic, lien) ou adresse a laquelle ecrire (mail).
	Cible string `json:"cible"`
	// Lien : page a ouvrir soi-meme (lien) ; vide sinon.
	Lien string `json:"lien"`
	// Ouvrable : l'application peut visiter ce lien a la place de la
	// personne (OuvrirLienDesinscriptionOutlook).
	Ouvrable bool `json:"ouvrable,omitempty"`
}

// PreparationDesinscription : resultat de PreparerDesinscriptionOutlook.
type PreparationDesinscription struct {
	OK     bool                  `json:"ok"`
	Code   string                `json:"code,omitempty"`
	Detail string                `json:"detail,omitempty"`
	Lignes []LigneDesinscription `json:"lignes"`
	// Autres : expediteurs choisis en plus de ceux qui sont listes (au-dela
	// de la limite d'une preparation).
	Autres int `json:"autres"`
}

// ResultatDesinscription : issue de la demande faite a un expediteur.
type ResultatDesinscription struct {
	Expediteur string `json:"expediteur"`
	OK         bool   `json:"ok"`
	// Code : "redirection" (le site renvoie ailleurs, rien n'est confirme),
	// "refus" (le site a repondu par une erreur), "adresse" (adresse
	// refusee), "reseau" (site injoignable), "inconnu" (pas de demande
	// preparee pour cet expediteur).
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// delaiDesinscription borne la lecture des en-tetes, puis chaque demande.
const delaiDesinscription = 60 * time.Second

// PreparerDesinscriptionOutlook lit, pour chaque expediteur des messages
// uids, ce que son message le plus recent propose pour se desabonner
// (lecture seule). Les adresses des demandes « en un clic » sont gardees ici,
// pour SeDesinscrireOutlook : elles ne repassent pas par le front.
func (a *App) PreparerDesinscriptionOutlook(id string, uids []uint32) PreparationDesinscription {
	return a.preparerDesinscription(id, delaiDesinscription, true, func(cc *cache.Cache, compte comptes.Compte) ([]cache.ExpediteurChoisi, int, error) {
		return cc.ExpediteursDe(uids, expediteursMax, compte.Adresse)
	})
}

// preparerDesinscription lit ce que proposent les expediteurs rendus par
// choisir (lecture seule de leur message recu le plus recent), et le note
// dans le suivi des lettres d'information. garder : les adresses des demandes
// « en un clic » et des liens a visiter sont gardees en memoire, a la place de
// celles de la preparation precedente, pour une action que la personne est
// sur le point de confirmer ; sinon rien n'est garde (simple lecture).
func (a *App) preparerDesinscription(id string, delai time.Duration, garder bool, choisir func(*cache.Cache, comptes.Compte) ([]cache.ExpediteurChoisi, int, error)) PreparationDesinscription {
	echec := func(code, detail string) PreparationDesinscription {
		return PreparationDesinscription{Code: code, Detail: detail, Lignes: []LigneDesinscription{}}
	}
	r, err := comptes.Lire()
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}
	c, ok := r.Compte(id)
	if !ok || !ecrituresOuvertes(*c) {
		return echec(synchro.ErreurAutre, "compte Microsoft inconnu")
	}
	compte := *c
	cc, err := a.lecteur(id)
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}
	expediteurs, autres, err := choisir(cc, compte)
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}
	res := PreparationDesinscription{OK: true, Lignes: []LigneDesinscription{}, Autres: autres}
	if garder {
		a.mu.Lock()
		delete(a.desinscriptions, id)
		delete(a.liensAOuvrir, id)
		a.mu.Unlock()
	}
	if len(expediteurs) == 0 {
		return res
	}
	derniers := make([]uint32, len(expediteurs))
	for i, e := range expediteurs {
		derniers[i] = e.Dernier
	}
	ctx, annuler := context.WithTimeout(a.contexte(), delai)
	defer annuler()
	debut := time.Now()
	lire := func(frais bool) (map[uint32]imap.EntetesListe, error) {
		return synchro.LireEntetesListe(ctx, cc, a.optionsLecture(compte, frais), derniers)
	}
	entetes, err := lire(false)
	if errors.Is(err, imap.ErrAuthentification) && ctx.Err() == nil && jetonRenouvelable(compte) {
		// Le jeton garde n'est plus accepte : un essai avec un jeton neuf.
		entetes, err = lire(true)
	}
	if err != nil {
		code := a.codeLecture(compte, err)
		log.Printf("desinscription %s : lecture des en-tetes en echec : %s (%v)", id, code, err)
		return echec(code, err.Error())
	}
	demandes, liens := map[string]string{}, map[string]string{}
	parMethode := map[string]int{}
	for _, e := range expediteurs {
		l := LigneDesinscription{Expediteur: e.Adresse, Nom: e.Nom, Messages: e.Messages, Taille: e.Taille, Methode: "illisible"}
		if lus, ok := entetes[e.Dernier]; ok {
			o := desinscription.Lire(lus.Desinscription, lus.Poste)
			l.Methode = o.Methode
			switch o.Methode {
			case desinscription.Clic:
				l.Cible = o.Hote
				demandes[e.Adresse] = o.URL
			case desinscription.Lien:
				l.Cible, l.Lien = o.Hote, o.URL
				if desinscription.Ouvrable(o.URL) {
					l.Ouvrable = true
					liens[e.Adresse] = o.URL
				}
			case desinscription.Mail:
				l.Cible = o.Adresse
			}
		}
		parMethode[l.Methode]++
		res.Lignes = append(res.Lignes, l)
		// Suivi des lettres d'information : ce que l'expediteur propose,
		// jamais l'adresse de la demande (elle se relit dans le message).
		if err := cc.NoterLettre(e.Adresse, l.Methode, l.Cible, l.Ouvrable, debut); err != nil {
			log.Printf("desinscription %s : suivi non ecrit (%v)", id, err)
		}
	}
	if garder {
		a.mu.Lock()
		a.desinscriptions[id] = demandes
		a.liensAOuvrir[id] = liens
		a.mu.Unlock()
	}
	// Ni les expediteurs ni les adresses ne vont au journal.
	log.Printf("desinscription %s : %d expediteurs lus en %v (%v)", id, len(expediteurs), time.Since(debut).Round(time.Millisecond), parMethode)
	return res
}

// noterDemande inscrit au suivi des lettres d'information qu'une demande
// vient d'etre acceptee (clic) ou un lien visite (lien).
func (a *App) noterDemande(id, expediteur, moyen string) {
	cc, err := a.lecteur(id)
	if err == nil {
		err = cc.NoterDemande(expediteur, moyen, time.Now())
	}
	if err != nil {
		log.Printf("desinscription %s : suivi non ecrit (%v)", id, err)
	}
}

// demandesEnParallele : demandes de desinscription envoyees en meme temps (a
// des sites differents), pour qu'un site qui ne repond pas ne fasse pas
// attendre tous les autres.
const demandesEnParallele = 4

// SeDesinscrireOutlook envoie la demande de desinscription « en un clic »
// aux expediteurs nommes, parmi ceux de la derniere preparation du compte.
// Chaque demande preparee ne sert qu'une fois. Les issues sont rendues dans
// l'ordre des expediteurs.
func (a *App) SeDesinscrireOutlook(id string, expediteurs []string) []ResultatDesinscription {
	out := make([]ResultatDesinscription, 0, len(expediteurs))
	liens := make([]string, 0, len(expediteurs))
	faits := map[string]bool{}
	a.mu.Lock()
	for _, e := range expediteurs {
		if faits[e] || len(out) >= expediteursMax {
			continue
		}
		faits[e] = true
		lien, ok := a.desinscriptions[id][e]
		delete(a.desinscriptions[id], e)
		res := ResultatDesinscription{Expediteur: e}
		if !ok {
			res.Code = "inconnu"
		}
		out = append(out, res)
		liens = append(liens, lien)
	}
	a.mu.Unlock()

	var attente sync.WaitGroup
	places := make(chan struct{}, demandesEnParallele)
	for i := range out {
		if liens[i] == "" {
			continue
		}
		attente.Add(1)
		places <- struct{}{}
		go func(res *ResultatDesinscription, lien string) {
			defer attente.Done()
			defer func() { <-places }()
			ctx, annuler := context.WithTimeout(a.contexte(), delaiDesinscription)
			defer annuler()
			err := a.demanderDesinscription(ctx, lien)
			var refus *desinscription.ErrRefus
			switch {
			case err == nil:
				res.OK = true
			case errors.Is(err, desinscription.ErrRedirection):
				res.Code = "redirection"
			case errors.Is(err, desinscription.ErrAdresse):
				res.Code = "adresse"
			case errors.As(err, &refus):
				res.Code, res.Detail = "refus", strconv.Itoa(refus.Statut)
			default:
				res.Code = "reseau"
			}
		}(&out[i], liens[i])
	}
	attente.Wait()
	reussies := 0
	for i, r := range out {
		if r.OK {
			reussies++
			a.noterDemande(id, r.Expediteur, "clic")
		}
		// A l'historique : chaque demande partie, acceptee ou non.
		if liens[i] != "" {
			a.noterDemarche(id, historique.Desinscription, r.Expediteur, r.OK, r.Code)
		}
	}
	log.Printf("desinscription %s : %d demandes, %d acceptees", id, len(out), reussies)
	return out
}

// oublierDesinscriptions : le compte part, ses demandes preparees aussi.
func (a *App) oublierDesinscriptions(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.desinscriptions, id)
	delete(a.liensAOuvrir, id)
}

// ResultatOuverture : ce qu'a donne la visite d'un lien de desinscription.
type ResultatOuverture struct {
	Expediteur string `json:"expediteur"`
	// OK : le site a servi une page. Ce n'est pas la preuve que la
	// desinscription est faite : Texte montre ce qu'il a repondu.
	OK bool `json:"ok"`
	// Code : "redirection" (le site renvoie vers une adresse refusee, ou
	// sans fin), "refus" (le site a repondu par une erreur), "adresse"
	// (adresse refusee), "reseau" (site injoignable : le lien reste
	// disponible pour un nouvel essai), "inconnu" (pas de lien prepare pour
	// cet expediteur).
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Site : celui qui a repondu, apres les redirections eventuelles.
	Site string `json:"site,omitempty"`
	// Texte : debut du texte lisible de la page (extraitPage caracteres au
	// plus) ; vide si la page n'en a pas (image, document, page qui ne
	// s'affiche qu'avec un navigateur).
	Texte   string `json:"texte,omitempty"`
	Tronque bool   `json:"tronque,omitempty"`
}

// extraitPage borne le texte montre d'une page visitee.
const extraitPage = 600

// texteDeLaPage rend le debut du texte lisible d'une page servie par un
// site, d'apres le type de contenu qu'il annonce.
func texteDeLaPage(p desinscription.Page) (string, bool) {
	genre, params, err := mime.ParseMediaType(p.Type)
	if err != nil || genre == "" {
		// Type absent ou illisible : d'apres le debut du contenu.
		genre, params, _ = mime.ParseMediaType(http.DetectContentType(p.Corps))
	}
	switch genre {
	case "text/html", "application/xhtml+xml":
		return imap.TexteDePage(p.Corps, params["charset"], true, extraitPage)
	case "text/plain":
		return imap.TexteDePage(p.Corps, params["charset"], false, extraitPage)
	}
	return "", false
}

// OuvrirLienDesinscriptionOutlook visite, a la place de la personne, le lien
// de desinscription de l'expediteur nomme, parmi ceux de la derniere
// preparation du compte : pour un lien sans demande « en un clic », quand
// l'ouvrir soi-meme n'est pas pratique. Certains sites desinscrivent des la
// visite, d'autres attendent une confirmation sur leur page : le resultat
// montre ce que le site a repondu, a la personne de juger. Un lien visite ne
// sert qu'une fois, sauf si le site n'a pas pu etre joint.
func (a *App) OuvrirLienDesinscriptionOutlook(id, expediteur string) ResultatOuverture {
	res := ResultatOuverture{Expediteur: expediteur}
	a.mu.Lock()
	lien, ok := a.liensAOuvrir[id][expediteur]
	delete(a.liensAOuvrir[id], expediteur)
	a.mu.Unlock()
	if !ok {
		res.Code = "inconnu"
		return res
	}
	ctx, annuler := context.WithTimeout(a.contexte(), delaiDesinscription)
	defer annuler()
	page, err := a.ouvrirLien(ctx, lien)
	var refus *desinscription.ErrRefus
	switch {
	case err == nil:
		res.OK, res.Site = true, page.Hote
		res.Texte, res.Tronque = texteDeLaPage(page)
		res.Tronque = res.Tronque || page.Tronque && res.Texte != ""
		a.noterDemande(id, expediteur, "lien")
	case errors.Is(err, desinscription.ErrRedirection):
		res.Code = "redirection"
	case errors.Is(err, desinscription.ErrAdresse):
		res.Code = "adresse"
	case errors.As(err, &refus):
		res.Code, res.Detail = "refus", strconv.Itoa(refus.Statut)
	default:
		// Site injoignable : rien n'a ete fait, le lien reste a essayer.
		res.Code = "reseau"
		a.mu.Lock()
		if m := a.liensAOuvrir[id]; m != nil {
			m[expediteur] = lien
		}
		a.mu.Unlock()
	}
	a.noterDemarche(id, historique.Lien, expediteur, res.OK, res.Code)
	issue := res.Code
	if res.OK {
		issue = "page servie"
	}
	// Ni l'expediteur ni l'adresse ne vont au journal.
	log.Printf("desinscription %s : lien visite, %s", id, issue)
	return res
}
