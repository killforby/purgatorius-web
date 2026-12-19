// Package app porte la struct App : les bindings exposes au front et
// l'orchestration (comptes, synchro Gmail, cache).
package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/desinscription"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/microsoft"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/signalspam"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App est l'objet lie au front par Wails : ses methodes exportees deviennent
// des fonctions JS dans frontend/wailsjs/go/app/App.js.
type App struct {
	ctx     context.Context
	version string

	mu           sync.Mutex
	synchros     map[string]*enCours              // synchros en cours, par compte
	lecteurs     map[string]*cache.Cache          // connexions de lecture du treemap, par compte
	suppressions map[string]bool                  // comptes en cours de suppression
	corbeilles   map[string]*ProgressionCorbeille // mises a la corbeille en cours, par compte : dernier avancement
	apercus      map[string]*apercuEnCours        // apercu de message en cours, par compte (Outlook)
	jetonsApercu map[string]jetonApercu           // jeton d'acces recent, reutilise pour les apercus, par compte
	recherches   map[string]*rechercheTexte       // recherche dans le texte des mails, par compte (Outlook)
	// desinscriptions : demandes de desinscription « en un clic » preparees,
	// par compte puis par expediteur (adresse de la demande).
	desinscriptions map[string]map[string]string
	// liensAOuvrir : liens de desinscription (sans demande en un clic) que
	// l'application peut visiter a la place de la personne, par compte puis
	// par expediteur. Gardes ici comme les demandes : l'adresse visitee ne
	// vient jamais du front.
	liensAOuvrir map[string]map[string]string

	muAvis    sync.Mutex
	misDeCote map[string]string // Purgatoire mis de cote a l'ouverture, par compte : nom du fichier

	fenetre       EtatFenetre // dernier etat de fenetre enregistre
	fenetreConnue bool

	muMS        sync.Mutex
	connexionMS *connexionMS // connexion Microsoft en cours, avant AjouterCompte
	muJetonsMS  sync.Mutex   // un seul echange de jeton de rafraichissement a la fois
	// reglagesMS : application enregistree chez Microsoft et ses adresses
	// (remplace dans les tests : fausse plateforme d'identite).
	reglagesMS func() microsoft.Reglages

	// emettre envoie un evenement au front (remplace dans les tests).
	emettre func(nom string, donnees any)
	// connecterIMAP remplace la connexion au serveur IMAP, Gmail ou Outlook
	// (tests : faux serveur).
	connecterIMAP func(ctx context.Context) (*imap.Client, error)
	// supprimerSecret efface le secret d'un compte (remplace dans les tests).
	supprimerSecret func(secrets.Cle) error
	// demanderDesinscription envoie une demande de desinscription « en un
	// clic » (remplace dans les tests : aucun site n'est joint).
	demanderDesinscription func(ctx context.Context, lien string) error
	// ouvrirLien visite un lien de desinscription ; remplacable en test.
	ouvrirLien func(ctx context.Context, lien string) (desinscription.Page, error)

	// Synchro automatique (synchro_auto.go). activite : derniere action de
	// la personne a l'ecran ; essaisAuto : dernier lancement automatique de
	// chaque compte, reussi ou non.
	activite   time.Time
	essaisAuto map[string]time.Time
	// motsDePasseRefuses : boites IMAP generiques dont le serveur vient de
	// refuser le mot de passe. La synchro automatique ne les relance plus
	// tant que le mot de passe n'a pas ete change ou qu'une synchro n'a pas
	// reussi : des refus repetes peuvent faire bloquer la boite par son
	// fournisseur.
	motsDePasseRefuses map[string]bool

	// blocageFait : comptes dont les expediteurs bloques viennent d'etre
	// appliques ; la synchro de rattrapage qui suit ne les applique pas une
	// seconde fois (blocage_microsoft.go).
	blocageFait map[string]bool
	// signalSpam : client du service Signal Spam (nil : le vrai, cree a la
	// demande ; un faux dans les tests). signalements : comptes dont un
	// signalement est en cours.
	signalSpam   *signalspam.Client
	signalements map[string]bool
	// notees : actions notees a l'historique depuis le demarrage (rythme de
	// son elagage).
	notees int
}

// enCours : une synchro qui tourne ; fini est ferme quand sa goroutine a
// termine (base fermee, plus aucune ecriture).
type enCours struct {
	annuler context.CancelFunc
	fini    chan struct{}
	// derniere : dernier avancement emis (sous App.mu), redonne a un ecran
	// qui s'ouvre en pleine synchro.
	derniere *Progression
}

// NewApp cree l'App. Le contexte Wails n'est connu qu'au demarrage (startup).
func NewApp() *App {
	return &App{version: versionDev, synchros: map[string]*enCours{}, lecteurs: map[string]*cache.Cache{}, suppressions: map[string]bool{}, corbeilles: map[string]*ProgressionCorbeille{},
		apercus: map[string]*apercuEnCours{}, jetonsApercu: map[string]jetonApercu{}, recherches: map[string]*rechercheTexte{},
		desinscriptions: map[string]map[string]string{}, demanderDesinscription: desinscription.Demander,
		liensAOuvrir: map[string]map[string]string{}, ouvrirLien: desinscription.Ouvrir,
		essaisAuto: map[string]time.Time{}, blocageFait: map[string]bool{}, motsDePasseRefuses: map[string]bool{}, signalements: map[string]bool{},
		misDeCote: map[string]string{}, emettre: func(string, any) {}, supprimerSecret: secrets.Supprimer, reglagesMS: microsoft.ReglagesParDefaut}
}

// errSuppression : le compte est en cours de suppression.
var errSuppression = errors.New("compte en cours de suppression")

// verifierCompte (a.mu tenu) refuse un compte inconnu du registre ou en cours
// de suppression : rien ne doit creer ses fichiers (cache, Purgatoire) alors
// que la suppression les efface, ni pour un identifiant quelconque.
func (a *App) verifierCompte(id string) error {
	if a.suppressions[id] {
		return errSuppression
	}
	// La vue « spam et corbeille » d'un compte Gmail vit et meurt avec lui.
	if parent, ok := comptes.ParentRebut(id); ok && a.suppressions[parent] {
		return errSuppression
	}
	r, err := comptes.Lire()
	if err != nil {
		return err
	}
	if _, ok := r.Vue(id); !ok {
		return errors.New("compte inconnu")
	}
	return nil
}

// startup est appele par Wails une fois la fenetre creee.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.emettre = func(nom string, donnees any) { wailsruntime.EventsEmit(ctx, nom, donnees) }
	a.verifierCaches()
	go a.entretenirHistorique()
	go a.veilleSynchroAuto(ctx)
}

// shutdown interrompt proprement les synchros en cours : elles reprendront au
// prochain lancement (seuls les messages manquants sont relus).
func (a *App) shutdown(context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range a.synchros {
		s.annuler()
	}
	for _, c := range a.lecteurs {
		c.Fermer()
	}
	a.AnnulerConnexionMicrosoft()
}
