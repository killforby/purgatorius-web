package app

// Recherche par mots dans la carte. La recherche rapide est un filtre du
// cache (objet, expediteur, destinataire), valable pour tous les comptes. La
// recherche dans le texte des mails, pour les boites Outlook, est faite par
// le serveur : ses resultats sont gardes en memoire (une selection par
// compte, pour les mots cherches) et joints au filtre quand le front le
// demande pour ces memes mots.

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/synchro"
)

// EvRecherche : avancement d'une recherche dans le texte (donnees :
// ProgressionRecherche).
const EvRecherche = "recherche:progression"

// ProgressionRecherche : dossier en cours de fouille.
type ProgressionRecherche struct {
	Compte  string `json:"compte"`
	Dossier string `json:"dossier"`
	Faits   int    `json:"faits"`
	Total   int    `json:"total"`
}

// ResultatRechercheTexte : resultat de RechercherTexteOutlook.
type ResultatRechercheTexte struct {
	OK     bool   `json:"ok"`
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Trouves : messages de la carte dont le texte contient les mots.
	Trouves int `json:"trouves"`
	// Dossiers interroges ; Ignores : dossiers sautes (changes depuis la
	// derniere synchro, ou refuses par le serveur).
	Dossiers int `json:"dossiers"`
	Ignores  int `json:"ignores"`
	// SansAccents : le serveur ne cherche que des mots sans accent ; Mots :
	// les mots tels qu'ils lui ont ete envoyes.
	SansAccents bool   `json:"sansAccents"`
	Mots        string `json:"mots"`
}

// TotauxRecherche : ce que la recherche retient dans la carte, pour son
// resume. Rapide : par l'objet, l'expediteur ou le destinataire. Nombre et
// Taille : avec, en plus, les messages trouves dans le texte quand une
// recherche dans le texte existe pour ces mots (Texte).
type TotauxRecherche struct {
	RapideNombre int   `json:"rapideNombre"`
	RapideTaille int64 `json:"rapideTaille"`
	Nombre       int   `json:"nombre"`
	Taille       int64 `json:"taille"`
	Texte        bool  `json:"texte"`
}

// Codes propres a la recherche dans le texte.
const (
	rechercheVide       = "recherche_vide"
	rechercheImpossible = "recherche_impossible"
)

// delaiRecherche borne une recherche dans le texte, tous dossiers compris.
const delaiRecherche = 5 * time.Minute

// rechercheTexte : la recherche dans le texte d'un compte. En cours tant que
// annuler n'est pas nil ; terminee, elle porte sa selection.
type rechercheTexte struct {
	cle       string // mots plies (cache.CleRecherche)
	selection int64  // 0 : pas (encore) de resultat
	annuler   context.CancelFunc
}

// joindreRecherche attache a une requete de la carte les messages trouves
// dans le texte, si le front le demande (Texte) et qu'une recherche terminee
// porte sur les memes mots.
func (a *App) joindreRecherche(id string, m *cache.Mots) {
	if !m.Texte {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if r := a.recherches[id]; r != nil && r.selection != 0 && r.cle == cache.CleRecherche(m.Recherche) {
		m.Joindre(r.selection)
	}
}

// TotauxRecherche compte ce que la recherche retient sous les filtres de la
// carte (boite, lecture et, pour une boite Gmail, libelle).
func (a *App) TotauxRecherche(id, boite, lecture, recherche, libelle string) (TotauxRecherche, error) {
	var t TotauxRecherche
	c, err := a.lecteur(id)
	if err != nil {
		return t, err
	}
	m := cache.Mots{Recherche: recherche, Libelle: libelle}
	if t.RapideNombre, t.RapideTaille, err = c.Total(boite, lecture, m); err != nil {
		return t, err
	}
	t.Nombre, t.Taille = t.RapideNombre, t.RapideTaille
	m.Texte = true
	a.joindreRecherche(id, &m)
	a.mu.Lock()
	r := a.recherches[id]
	t.Texte = r != nil && r.selection != 0 && r.cle == cache.CleRecherche(recherche)
	a.mu.Unlock()
	if t.Texte {
		if t.Nombre, t.Taille, err = c.Total(boite, lecture, m); err != nil {
			return t, err
		}
	}
	return t, nil
}

// RechercherTexteOutlook cherche les mots dans le texte des messages de la
// boite Outlook du compte id, dossier par dossier (EvRecherche a chaque
// dossier). Les messages trouves sont gardes pour ces mots : les requetes de
// la carte qui portent Texte les reunissent a la recherche rapide. Une
// recherche lancee pendant qu'une autre tourne pour le meme compte l'arrete.
func (a *App) RechercherTexteOutlook(id, recherche string) ResultatRechercheTexte {
	echec := func(code, detail string) ResultatRechercheTexte {
		return ResultatRechercheTexte{Code: code, Detail: detail}
	}
	cle := cache.CleRecherche(recherche)
	if cle == "" {
		return echec(rechercheVide, "")
	}
	r, err := comptes.Lire()
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}
	compte, ok := r.Vue(id)
	if !ok {
		return echec(synchro.ErreurAutre, "compte inconnu")
	}
	cc, err := a.lecteur(id)
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}

	ctx, annuler := context.WithTimeout(a.contexte(), delaiRecherche)
	defer annuler()
	moi := &rechercheTexte{cle: cle, annuler: annuler}
	a.mu.Lock()
	precedente := a.recherches[id]
	a.recherches[id] = moi
	a.mu.Unlock()
	liberer(precedente)

	debut := time.Now()
	chercher := func(frais bool) (synchro.BilanRecherche, error) {
		return synchro.RechercherTexteDossiers(ctx, cc, a.optionsLecture(compte, frais), recherche, func(dossier string, faits, total int) {
			a.emettre(EvRecherche, ProgressionRecherche{Compte: id, Dossier: dossier, Faits: faits, Total: total})
		})
	}
	b, err := chercher(false)
	if errors.Is(err, imap.ErrAuthentification) && ctx.Err() == nil && jetonRenouvelable(compte) {
		// Le jeton garde n'est plus accepte : un essai avec un jeton neuf.
		b, err = chercher(true)
	}
	if err != nil {
		a.mu.Lock()
		if a.recherches[id] == moi {
			delete(a.recherches, id)
		}
		a.mu.Unlock()
		code := ""
		switch {
		case errors.Is(err, synchro.ErrRechercheVide):
			code = rechercheVide
		case errors.Is(err, synchro.ErrRechercheImpossible):
			code = rechercheImpossible
		default:
			code = a.codeLecture(compte, err)
		}
		if code != synchro.ErreurAnnulee {
			log.Printf("recherche dans le texte %s en echec : %s (%v)", id, code, err)
		}
		return echec(code, err.Error())
	}
	// Les mots cherches ne vont pas au journal.
	log.Printf("recherche dans le texte %s : %d messages trouves dans %d dossiers (%d sautes), sans accents : %v, en %v",
		id, len(b.UIDs), b.Dossiers, b.Ignores, b.SansAccents, time.Since(debut).Round(time.Millisecond))
	selection := cache.EnregistrerSelection(b.UIDs)
	a.mu.Lock()
	garde := a.recherches[id] == moi
	if garde {
		moi.selection, moi.annuler = selection, nil
	}
	a.mu.Unlock()
	if !garde {
		// Une autre recherche (ou un oubli) a pris la place pendant la fin de
		// celle-ci : son resultat ne sert plus.
		cache.OublierSelection(selection)
		return echec(synchro.ErreurAnnulee, "")
	}
	return ResultatRechercheTexte{OK: true, Trouves: len(b.UIDs), Dossiers: b.Dossiers, Ignores: b.Ignores, SansAccents: b.SansAccents, Mots: strings.Join(b.Mots, " ")}
}

// liberer arrete une recherche en cours et rend sa selection.
func liberer(r *rechercheTexte) {
	if r == nil {
		return
	}
	if r.annuler != nil {
		r.annuler()
	}
	if r.selection != 0 {
		cache.OublierSelection(r.selection)
	}
}

// OublierRechercheTexte arrete la recherche dans le texte du compte si elle
// tourne, et rend ses resultats : le champ de recherche a ete vide ou change,
// l'arret a ete demande, le compte part.
func (a *App) OublierRechercheTexte(id string) {
	a.mu.Lock()
	r := a.recherches[id]
	delete(a.recherches, id)
	a.mu.Unlock()
	liberer(r)
}
