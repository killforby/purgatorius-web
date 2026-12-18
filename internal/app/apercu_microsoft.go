package app

// Apercu d'un message d'une boite Outlook : son texte et la liste de ses
// pieces jointes, lus dans la boite au moment ou la personne le demande.
// Rien n'est garde (ni dans le cache, ni sur le disque), aucune piece jointe
// n'est telechargee, et le message n'est pas marque comme lu.

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/synchro"
)

// PieceApercu : une piece jointe du message (nom, categorie, taille du
// fichier). Integree : image placee dans le corps du message.
type PieceApercu struct {
	Nom      string `json:"nom"`
	Type     string `json:"type"`
	Taille   int64  `json:"taille"`
	Integree bool   `json:"integree"`
}

// ApercuMessageMS : resultat de ApercuMessageOutlook.
type ApercuMessageMS struct {
	OK     bool   `json:"ok"`
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
	Texte  string `json:"texte"`
	// Tronque : le texte est plus long que ce qui est montre.
	Tronque bool `json:"tronque"`
	// DepuisHTML : le message n'a pas de version texte ; Texte est sa
	// version HTML sans balises.
	DepuisHTML bool `json:"depuisHtml"`
	// Incomplet : seul le debut du message a pu etre lu, des pieces jointes
	// peuvent manquer.
	Incomplet bool          `json:"incomplet"`
	Pieces    []PieceApercu `json:"pieces"`
}

// Codes propres a l'apercu.
const (
	// apercuAbsent : le message n'est plus la ou la derniere synchro l'a vu.
	apercuAbsent = "apercu_absent"
	// apercuNumerotation : son dossier a ete renumerote depuis.
	apercuNumerotation = "numerotation"
)

// delaiApercu borne un apercu, de la demande de jeton a la derniere lecture.
const delaiApercu = 45 * time.Second

// dureeJetonApercu : temps pendant lequel un jeton d'acces sert aux apercus
// suivants (Microsoft les donne valables une heure environ).
const dureeJetonApercu = 5 * time.Minute

type jetonApercu struct {
	acces  string
	jusqua time.Time
}

// apercuEnCours : un apercu qui lit la boite, et de quoi l'interrompre.
type apercuEnCours struct{ annuler context.CancelFunc }

// ApercuMessageOutlook lit le texte et les pieces jointes du message uid du
// compte id. Un apercu demande pendant qu'un autre est en cours pour le meme
// compte l'annule (code « annulee ») : seul le dernier message choisi compte.
func (a *App) ApercuMessageOutlook(id string, uid uint32) ApercuMessageMS {
	echec := func(code, detail string) ApercuMessageMS {
		return ApercuMessageMS{Code: code, Detail: detail, Pieces: []PieceApercu{}}
	}
	r, err := comptes.Lire()
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}
	c, ok := r.Compte(id)
	if !ok || !c.ADossiers() {
		return echec(synchro.ErreurAutre, "compte a dossiers inconnu")
	}
	compte := *c
	cc, err := a.lecteur(id)
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}

	ctx, annuler := context.WithTimeout(a.contexte(), delaiApercu)
	defer annuler()
	moi := &apercuEnCours{annuler: annuler}
	a.mu.Lock()
	if precedent := a.apercus[id]; precedent != nil {
		precedent.annuler()
	}
	a.apercus[id] = moi
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		if a.apercus[id] == moi {
			delete(a.apercus, id)
		}
		a.mu.Unlock()
	}()

	debut := time.Now()
	lire := func(frais bool) (imap.Apercu, error) {
		return synchro.ApercuDossiers(ctx, cc, a.optionsLecture(compte, frais), uid)
	}
	ap, err := lire(false)
	if errors.Is(err, imap.ErrAuthentification) && ctx.Err() == nil && jetonRenouvelable(compte) {
		// Le jeton garde n'est plus accepte : un essai avec un jeton neuf.
		ap, err = lire(true)
	}
	if err != nil {
		code := ""
		switch {
		case errors.Is(err, synchro.ErrApercuAbsent):
			code = apercuAbsent
		case errors.Is(err, synchro.ErrNumerotation):
			code = apercuNumerotation
		default:
			code = a.codeLecture(compte, err)
		}
		if code != synchro.ErreurAnnulee {
			log.Printf("apercu %s en echec : %s (%v)", id, code, err)
		}
		return echec(code, err.Error())
	}
	// Ni l'objet, ni le texte, ni les noms de fichiers ne vont au journal.
	log.Printf("apercu %s : %d caracteres, %d pieces jointes, en %v", id, len([]rune(ap.Texte)), len(ap.Pieces), time.Since(debut).Round(time.Millisecond))
	res := ApercuMessageMS{OK: true, Texte: ap.Texte, Tronque: ap.Tronque, DepuisHTML: ap.DepuisHTML, Incomplet: ap.Incomplet, Pieces: []PieceApercu{}}
	for _, p := range ap.Pieces {
		res.Pieces = append(res.Pieces, PieceApercu{Nom: p.Nom, Type: p.Type, Taille: p.Taille, Integree: p.Integree})
	}
	return res
}

// jetonPourApercu rend un jeton d'acces pour lire un message. Un jeton
// obtenu depuis peu pour un apercu est reutilise (feuilleter des messages ne
// redemande pas un jeton a chaque fois) ; frais en impose un neuf.
func (a *App) jetonPourApercu(ctx context.Context, c comptes.Compte, frais bool) (string, error) {
	a.mu.Lock()
	j, ok := a.jetonsApercu[c.ID]
	a.mu.Unlock()
	if ok && !frais && time.Now().Before(j.jusqua) {
		return j.acces, nil
	}
	acces, err := a.jetonMicrosoft(ctx, c)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		delete(a.jetonsApercu, c.ID)
		return "", err
	}
	a.jetonsApercu[c.ID] = jetonApercu{acces: acces, jusqua: time.Now().Add(dureeJetonApercu)}
	return acces, nil
}

// oublierApercu : le compte part ou change de jeton, rien n'est garde.
func (a *App) oublierApercu(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if x := a.apercus[id]; x != nil {
		x.annuler()
	}
	delete(a.apercus, id)
	delete(a.jetonsApercu, id)
}
