package app

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/synchro"
)

// Evenements envoyes au front.
const (
	EvProgression = "synchro:progression"
	EvTerminee    = "synchro:terminee"
	EvErreur      = "synchro:erreur"
	// EvVidage : le cache vient d'etre vide (UIDVALIDITY changee), le compte
	// repasse en premiere synchro ; le front quitte la carte.
	EvVidage = "synchro:vidage"
)

// Progression : evenement synchro:progression.
type Progression struct {
	Compte          string  `json:"compte"`
	Etape           string  `json:"etape"`
	Faits           int     `json:"faits"`
	Total           int     `json:"total"`
	DejaEnCache     int     `json:"dejaEnCache"`
	Volume          int64   `json:"volume"`
	Debit           float64 `json:"debit"`
	RestantSecondes int     `json:"restantSecondes"`
	Annee           int     `json:"annee"`
	Domaines        int     `json:"domaines"`
	Expediteurs     int     `json:"expediteurs"`
}

// FinSynchro : evenement synchro:terminee ou synchro:erreur.
type FinSynchro struct {
	Compte     string `json:"compte"`
	Lus        int    `json:"lus"`
	Supprimes  int    `json:"supprimes"`
	Actualises int    `json:"actualises"`
	Total      int    `json:"total"`
	Code       string `json:"code"`
	Detail     string `json:"detail"`
}

// SynchroEnCours indique si le compte est en cours de synchro.
func (a *App) SynchroEnCours(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.synchros[id]
	return ok
}

// LancerSynchro demarre (ou reprend) la synchro du compte en arriere-plan. Sans
// effet si elle tourne deja. La progression arrive par evenements.
func (a *App) LancerSynchro(id string) error {
	r, err := comptes.Lire()
	if err != nil {
		return err
	}
	// Vue : un compte enregistre, ou la vue « spam et corbeille » d'un compte
	// Gmail (une boite a dossiers sur le serveur de Gmail, gmail_rebut.go).
	c, ok := r.Vue(id)
	if !ok {
		return errors.New("compte inconnu")
	}
	// Gmail : « Tous les messages », par mot de passe d'application.
	// Outlook : dossier par dossier, par jeton OAuth (demande a chaque
	// connexion, voir lectureMicrosoft). IMAP generique : dossier par
	// dossier, par mot de passe, sur le serveur du compte (lectureIMAP).
	// Chaque secret ne part que vers le serveur de son fournisseur : un
	// fournisseur inconnu n'est jamais traite comme un Gmail.
	var l lecture
	switch c.Fournisseur() {
	case comptes.FournisseurMicrosoft:
		l = a.lectureMicrosoft(c)
	case comptes.FournisseurIMAP:
		l = a.lectureIMAP(c)
	case comptes.FournisseurGmail:
		mdp, err := secrets.Lire(secrets.Cle{ID: id, Adresse: c.Adresse})
		if err != nil {
			return err
		}
		l = a.lectureGmail(c.Adresse, mdp)
		l.gmail = true
		// Le spam et la corbeille de Gmail ne sont pas dans « Tous les
		// messages » : leur vue est synchronisee a la suite.
		if suiteRebut {
			l.apres = func() { a.synchroniserRebut(id) }
		}
	default:
		return errors.New("fournisseur de messagerie inconnu")
	}
	a.mu.Lock()
	if s, ok := a.synchros[id]; ok {
		derniere := s.derniere
		a.mu.Unlock()
		// Deja en cours : l'ecran qui vient de s'ouvrir (page rechargee,
		// autre appareil dans la version web) recoit l'avancement sans
		// attendre le lot suivant.
		if derniere != nil {
			a.emettre(EvProgression, *derniere)
		}
		return nil
	}
	// Revu sous verrou : une suppression a pu commencer (ou finir) pendant la
	// lecture du secret, sans trouver cette synchro a arreter.
	if err := a.verifierCompte(id); err != nil {
		a.mu.Unlock()
		return err
	}
	// Pendant une mise a la corbeille, la synchro attend : elle relirait des
	// messages en cours de deplacement.
	if a.corbeilles[id] != nil {
		a.mu.Unlock()
		return errCorbeilleEnCours
	}
	ctx, annuler := context.WithCancel(a.contexte())
	s := &enCours{annuler: annuler, fini: make(chan struct{})}
	a.synchros[id] = s
	a.mu.Unlock()

	go a.synchroniser(ctx, s, id, l)
	return nil
}

// lecture : la synchro propre au fournisseur du compte, et le classement de
// ses erreurs pour l'IHM.
type lecture struct {
	lancer func(ctx context.Context, cc *cache.Cache, avantVidage func() error, rappel func(synchro.Progression)) (synchro.Bilan, error)
	code   func(error) string
	// dossiers : boite lue dossier par dossier (Outlook). Apres une synchro
	// reussie, les expediteurs bloques sont appliques (blocage_microsoft.go).
	dossiers bool
	// apres (peut etre nil) : a faire une fois la synchro reussie et close.
	apres func()
	// gmail : boite Gmail. Apres une synchro reussie, les expediteurs bloques
	// sont appliques, comme pour une boite a dossiers.
	gmail bool
}

func (a *App) lectureGmail(adresse, mdp string) lecture {
	return lecture{
		lancer: func(ctx context.Context, cc *cache.Cache, avantVidage func() error, rappel func(synchro.Progression)) (synchro.Bilan, error) {
			return synchro.Lancer(ctx, cc, synchro.Options{Adresse: adresse, MotDePasse: mdp, AvantVidage: avantVidage, Connecter: a.connecterIMAP}, rappel)
		},
		code: synchro.CodeErreur,
	}
}

// PauseSynchro interrompt la synchro du compte ; elle reprendra ou elle s'est
// arretee au prochain LancerSynchro.
func (a *App) PauseSynchro(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s, ok := a.synchros[id]; ok {
		s.annuler()
	}
}

// arreterSynchro interrompt la synchro du compte et attend que sa goroutine
// ait fini (base fermee), au plus delai.
func (a *App) arreterSynchro(id string, delai time.Duration) error {
	a.mu.Lock()
	s, ok := a.synchros[id]
	a.mu.Unlock()
	if !ok {
		return nil
	}
	s.annuler()
	select {
	case <-s.fini:
		return nil
	case <-time.After(delai):
		return errors.New("la synchro du compte ne s'arrete pas, reessayez dans un instant")
	}
}

func (a *App) synchroniser(ctx context.Context, s *enCours, id string, l lecture) {
	// suite : ce qui reste a faire une fois la synchro close (base fermee,
	// compte libre pour une ecriture).
	var suite func()
	defer func() {
		a.mu.Lock()
		delete(a.synchros, id)
		a.mu.Unlock()
		close(s.fini)
		if suite != nil {
			go suite()
		}
	}()
	fin := func(f FinSynchro) {
		f.Compte = id
		if f.Code != "" {
			log.Printf("synchro %s interrompue : %s", id, f.Code)
			a.emettre(EvErreur, f)
		} else {
			a.emettre(EvTerminee, f)
		}
	}
	cc, err := a.ouvrirCache(id)
	if err != nil {
		fin(FinSynchro{Code: synchro.ErreurAutre, Detail: err.Error()})
		return
	}
	defer cc.Fermer()
	debut := time.Now()
	// Cache vide (UIDVALIDITY changee) : le compte n'est plus complet tant que
	// la relecture n'est pas finie. Interrompue, elle reprendra a l'ecran de
	// synchro au lancement suivant, au lieu d'une carte partielle.
	avantVidage := func() error {
		_, err := comptes.Modifier(func(r *comptes.Registre) error {
			if c, ok := r.Compte(id); ok {
				c.SynchroComplete = false
			}
			return nil
		})
		if err == nil {
			a.emettre(EvVidage, FinSynchro{Compte: id})
		}
		return err
	}
	b, err := l.lancer(ctx, cc, avantVidage, func(p synchro.Progression) {
		ev := Progression{Compte: id, Etape: p.Etape, Faits: p.Faits, Total: p.Total, DejaEnCache: p.DejaEnCache, Volume: p.Volume,
			Debit: p.Debit, RestantSecondes: int(p.Restant.Seconds()), Annee: p.AnneeLaPlusVieille}
		// Le rappel s'execute dans la goroutine de synchro, entre deux lots :
		// la base n'est pas en cours d'ecriture.
		if res, err := cc.Resumer(); err == nil {
			ev.Domaines, ev.Expediteurs = res.Domaines, res.Expediteurs
			ev.Volume = res.Taille
		}
		a.mu.Lock()
		s.derniere = &ev
		a.mu.Unlock()
		a.emettre(EvProgression, ev)
	})
	if err != nil {
		code := l.code(err)
		if code == erreurIMAPAuth {
			a.noterMotDePasseRefuse(id, true)
		}
		fin(FinSynchro{Code: code, Detail: err.Error()})
		return
	}
	a.noterMotDePasseRefuse(id, false)
	maintenant := time.Now().UTC()
	if _, err := comptes.Modifier(func(r *comptes.Registre) error {
		if c, ok := r.Compte(id); ok {
			c.SynchroComplete = true
			c.DerniereSynchro = &maintenant
		}
		return nil
	}); err != nil {
		// Sans ce marquage, l'ecran de synchro reviendrait : on le signale.
		fin(FinSynchro{Code: synchro.ErreurAutre, Detail: err.Error()})
		return
	}
	log.Printf("synchro %s terminee : %d lus sur %d, %d actualises, en %v", id, b.Lus, b.Total, b.Actualises, time.Since(debut).Round(time.Second))
	fin(FinSynchro{Lus: b.Lus, Supprimes: b.Supprimes, Actualises: b.Actualises, Total: b.Total})
	// Messages d'expediteurs bloques a deplacer : boite a dossiers ou l'on
	// ecrit, ou boite Gmail (vers son spam).
	appliquer := (l.dossiers || l.gmail) && a.blocagesAAppliquer(id, cc)
	switch {
	case appliquer && l.apres != nil:
		apres := l.apres
		suite = func() { a.appliquerBlocages(id, false); apres() }
	case appliquer:
		suite = func() { a.appliquerBlocages(id, false) }
	case l.apres != nil:
		suite = l.apres
	}
}

// ResumeCompte : chiffres globaux du cache d'un compte.
func (a *App) ResumeCompte(id string) (cache.Resume, error) {
	c, err := a.lecteur(id)
	if err != nil {
		return cache.Resume{}, err
	}
	return c.Resumer()
}
