package app

// Comptes Microsoft (Outlook, Hotmail, Live). La connexion passe par OAuth
// (paquet microsoft) : code d'appareil d'abord, adresse collee si Microsoft
// refuse le code a l'identifiant d'application. Les jetons obtenus restent en
// memoire jusqu'a AjouterCompte ; seul le jeton de rafraichissement va dans le
// coffre, a la place du mot de passe d'application des comptes Gmail.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/microsoft"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/synchro"
)

// connexionMS : une connexion Microsoft en cours, entre « Se connecter » et
// l'enregistrement du compte. Une seule a la fois.
type connexionMS struct {
	adresse  string
	reglages microsoft.Reglages
	code     microsoft.CodeAppareil   // mode code : demande en attente
	demande  microsoft.DemandeAdresse // mode adresse : demande en attente
	annuler  context.CancelFunc       // attente du code en cours
	jetons   *microsoft.Jetons        // connexion aboutie
}

// Modes de connexion Microsoft, tels que l'IHM les presente.
const (
	modeMSCode    = "code"
	modeMSAdresse = "adresse"
)

// DemandeConnexionMS : ce que l'IHM affiche apres « Se connecter avec
// Microsoft ».
type DemandeConnexionMS struct {
	Mode string `json:"mode"` // "code", "adresse", ou "" si Code est rempli
	// Mode code : le code a saisir sur la page Adresse.
	CodeUtilisateur string `json:"codeUtilisateur"`
	Adresse         string `json:"adresse"`
	ExpireSecondes  int    `json:"expireSecondes"`
	// Mode adresse : la page de connexion a ouvrir.
	URL    string `json:"url"`
	Code   string `json:"code"`   // code d'erreur ("" si la demande est ouverte)
	Detail string `json:"detail"` // texte de l'erreur ou du refus du mode code
}

// ResultatConnexionMS : issue d'une connexion Microsoft.
type ResultatConnexionMS struct {
	OK bool `json:"ok"`
	// Code : "" si reussi. "bascule" : Microsoft refuse le code d'appareil a
	// l'identifiant d'application, la connexion continue par adresse collee
	// (URL). Sinon un code d'erreur (voir codeErreurMS).
	Code   string `json:"code"`
	Detail string `json:"detail"`
	URL    string `json:"url"`
}

// ResultatTestMS : controle d'une boite Outlook (diagnostic compris).
type ResultatTestMS struct {
	OK        bool                `json:"ok"`
	Messages  int                 `json:"messages"` // total des dossiers de la carte
	Dossiers  []microsoft.Dossier `json:"dossiers"`
	Capacites []string            `json:"capacites"`
	Code      string              `json:"code"`
	Detail    string              `json:"detail"`
}

// Codes d'erreur propres aux comptes Microsoft (traduits cote front).
const (
	erreurMSAbsente     = "ms_absente"     // pas de connexion en cours pour cette adresse
	erreurMSEnCours     = "ms_en_cours"    // une attente tourne deja
	erreurMSExpiree     = "ms_expiree"     // code non saisi a temps
	erreurMSRefusee     = "ms_refusee"     // refus sur la page Microsoft
	erreurMSReconnexion = "ms_reconnexion" // jeton de rafraichissement perime ou absent
	erreurMSSansCode    = "ms_sans_code"   // adresse collee sans code
	erreurMSEtat        = "ms_etat"        // adresse collee d'une autre demande
	erreurMSIMAP        = "ms_imap"        // connexion acceptee par Microsoft, boite refusee en IMAP
	erreurMSRefus       = "ms_refus"       // autre refus de Microsoft (detail)
	erreurMSLimite      = "ms_limite"      // le serveur limite le debit, meme apres attente
	// aucun identifiant d'application Microsoft n'est regle sur ce serveur
	erreurMSSansIdentifiant = "ms_sans_identifiant"
)

// codeErreurMS classe une erreur de connexion Microsoft pour l'IHM.
func codeErreurMS(err error) string {
	var e *microsoft.Erreur
	switch {
	case errors.Is(err, microsoft.ErrSansIdentifiant):
		return erreurMSSansIdentifiant
	case errors.Is(err, microsoft.ErrCodeExpire):
		return erreurMSExpiree
	case errors.Is(err, microsoft.ErrRefusee):
		return erreurMSRefusee
	case errors.Is(err, microsoft.ErrReconnexion), errors.Is(err, secrets.ErrAbsent):
		return erreurMSReconnexion
	case errors.Is(err, microsoft.ErrSansCode):
		return erreurMSSansCode
	case errors.Is(err, microsoft.ErrEtat):
		return erreurMSEtat
	case errors.Is(err, imap.ErrAuthentification):
		return erreurMSIMAP
	case errors.As(err, &e):
		return erreurMSRefus
	}
	return synchro.CodeErreur(err)
}

// DemarrerConnexionMicrosoft ouvre une connexion pour la boite adresse et
// remplace celle qui serait en cours. Mode code si Microsoft l'accorde a
// l'identifiant d'application, mode adresse sinon.
func (a *App) DemarrerConnexionMicrosoft(adresse string) DemandeConnexionMS {
	adresse = comptes.NormaliserAdresse(adresse)
	if !comptes.AdresseValide(adresse) {
		return DemandeConnexionMS{Code: "adresse_invalide"}
	}
	a.AnnulerConnexionMicrosoft()
	r := a.reglagesMS()
	cx := &connexionMS{adresse: adresse, reglages: r}
	d := DemandeConnexionMS{}
	ctx, annuler := context.WithTimeout(a.contexte(), 30*time.Second)
	defer annuler()
	code, err := r.DemanderCode(ctx)
	var e *microsoft.Erreur
	switch {
	case err == nil:
		cx.code = code
		d.Mode, d.CodeUtilisateur, d.Adresse = modeMSCode, code.Utilisateur, code.Adresse
		d.ExpireSecondes = int(time.Until(code.Expire).Seconds())
	case errors.As(err, &e):
		// Microsoft refuse le code d'appareil : la connexion reste possible
		// par la page de connexion et l'adresse collee.
		log.Printf("microsoft : connexion par code refusee (%v), repli sur l'adresse collee", err)
		dem, errA := r.PreparerAdresse(adresse)
		if errA != nil {
			return DemandeConnexionMS{Code: synchro.ErreurAutre, Detail: errA.Error()}
		}
		cx.demande = dem
		d.Mode, d.URL, d.Detail = modeMSAdresse, dem.URL, e.Error()
	default:
		return DemandeConnexionMS{Code: codeErreurMS(err), Detail: err.Error()}
	}
	a.muMS.Lock()
	a.connexionMS = cx
	a.muMS.Unlock()
	return d
}

// AttendreConnexionMicrosoft attend (mode code) que le code ait ete saisi et
// la connexion acceptee sur la page Microsoft. Bloque jusqu'a l'issue :
// reussite, expiration du code, refus, annulation, ou bascule en mode adresse.
func (a *App) AttendreConnexionMicrosoft() ResultatConnexionMS {
	a.muMS.Lock()
	cx := a.connexionMS
	if cx == nil || cx.code.Appareil == "" {
		a.muMS.Unlock()
		return ResultatConnexionMS{Code: erreurMSAbsente}
	}
	if cx.annuler != nil {
		a.muMS.Unlock()
		return ResultatConnexionMS{Code: erreurMSEnCours}
	}
	ctx, annuler := context.WithCancel(a.contexte())
	cx.annuler = annuler
	a.muMS.Unlock()

	j, err := cx.reglages.AttendreJetons(ctx, cx.code)
	annuler()

	a.muMS.Lock()
	defer a.muMS.Unlock()
	cx.annuler = nil
	if a.connexionMS != cx { // annulee ou remplacee pendant l'attente
		return ResultatConnexionMS{Code: synchro.ErreurAnnulee}
	}
	cx.code = microsoft.CodeAppareil{}
	if err == nil {
		cx.jetons = &j
		return ResultatConnexionMS{OK: true}
	}
	var e *microsoft.Erreur
	if errors.As(err, &e) && e.FluxRefuse() {
		if dem, errA := cx.reglages.PreparerAdresse(cx.adresse); errA == nil {
			log.Printf("microsoft : connexion par code refusee (%v), repli sur l'adresse collee", err)
			cx.demande = dem
			return ResultatConnexionMS{Code: "bascule", URL: dem.URL, Detail: e.Error()}
		}
	}
	a.connexionMS = nil
	return ResultatConnexionMS{Code: codeErreurMS(err), Detail: err.Error()}
}

// TerminerConnexionMicrosoft termine une connexion en mode adresse : collee
// est l'adresse de la page sur laquelle Microsoft a renvoye le navigateur
// (https://localhost/?code=...). Un collage sans code laisse la demande
// ouverte, pour un nouvel essai.
func (a *App) TerminerConnexionMicrosoft(collee string) ResultatConnexionMS {
	a.muMS.Lock()
	cx := a.connexionMS
	a.muMS.Unlock()
	if cx == nil || cx.demande.URL == "" {
		return ResultatConnexionMS{Code: erreurMSAbsente}
	}
	ctx, annuler := context.WithTimeout(a.contexte(), 45*time.Second)
	defer annuler()
	j, err := cx.reglages.EchangerAdresse(ctx, cx.demande, collee)
	a.muMS.Lock()
	defer a.muMS.Unlock()
	if a.connexionMS != cx {
		return ResultatConnexionMS{Code: synchro.ErreurAnnulee}
	}
	if err != nil {
		return ResultatConnexionMS{Code: codeErreurMS(err), Detail: err.Error()}
	}
	cx.jetons = &j
	cx.demande = microsoft.DemandeAdresse{}
	return ResultatConnexionMS{OK: true}
}

// AnnulerConnexionMicrosoft abandonne la connexion en cours (et les jetons
// qu'elle aurait obtenus). Sans effet s'il n'y en a pas.
func (a *App) AnnulerConnexionMicrosoft() {
	a.muMS.Lock()
	defer a.muMS.Unlock()
	if cx := a.connexionMS; cx != nil && cx.annuler != nil {
		cx.annuler()
	}
	a.connexionMS = nil
}

// jetonsEnAttente : jetons de la connexion aboutie pour adresse, s'il y en a.
func (a *App) jetonsEnAttente(adresse string) *microsoft.Jetons {
	a.muMS.Lock()
	defer a.muMS.Unlock()
	if cx := a.connexionMS; cx != nil && cx.jetons != nil && cx.adresse == adresse {
		return cx.jetons
	}
	return nil
}

// TesterConnexionMicrosoft controle la boite adresse avec les jetons de la
// connexion qui vient d'aboutir : dossiers et nombres de messages, en lecture
// seule. A appeler avant AjouterCompte.
func (a *App) TesterConnexionMicrosoft(adresse string) ResultatTestMS {
	adresse = comptes.NormaliserAdresse(adresse)
	j := a.jetonsEnAttente(adresse)
	if j == nil {
		return ResultatTestMS{Code: erreurMSAbsente}
	}
	return a.controlerBoiteMS(adresse, j.Acces)
}

// VerifierCompteMicrosoft controle la boite d'un compte enregistre : le jeton
// de rafraichissement du coffre est echange contre un jeton d'acces, puis la
// boite est lue comme par TesterConnexionMicrosoft.
func (a *App) VerifierCompteMicrosoft(id string) ResultatTestMS {
	r, err := comptes.Lire()
	if err != nil {
		return ResultatTestMS{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	c, ok := r.Compte(id)
	if !ok || c.Fournisseur() != comptes.FournisseurMicrosoft {
		return ResultatTestMS{Code: synchro.ErreurAutre, Detail: "compte Microsoft inconnu"}
	}
	ctx, annuler := context.WithTimeout(a.contexte(), 45*time.Second)
	defer annuler()
	jeton, err := a.jetonMicrosoft(ctx, *c)
	if err != nil {
		return ResultatTestMS{Code: codeErreurMS(err), Detail: err.Error()}
	}
	return a.controlerBoiteMS(c.Adresse, jeton)
}

// lectureMicrosoft : synchro d'une boite Outlook, dossier par dossier. Le
// jeton d'acces est demande a chaque connexion (il vit une heure environ, la
// premiere lecture d'une grosse boite peut durer plus).
func (a *App) lectureMicrosoft(c comptes.Compte) lecture {
	return lecture{
		lancer: func(ctx context.Context, cc *cache.Cache, _ func() error, rappel func(synchro.Progression)) (synchro.Bilan, error) {
			return synchro.LancerDossiers(ctx, cc, synchro.OptionsDossiers{
				Adresse:   c.Adresse,
				Jeton:     func(ctx context.Context) (string, error) { return a.jetonMicrosoft(ctx, c) },
				Connecter: a.connecterIMAP,
			}, rappel)
		},
		code: func(err error) string {
			if synchro.LimiteDeDebit(err) {
				return erreurMSLimite
			}
			return codeErreurMS(err)
		},
		dossiers: true,
	}
}

// jetonMicrosoft rend un jeton d'acces frais pour le compte. Microsoft peut
// renouveler le jeton de rafraichissement a cette occasion : le nouveau
// remplace alors l'ancien dans le coffre. Un seul echange a la fois, pour que
// deux appels ne se disputent pas le meme jeton.
func (a *App) jetonMicrosoft(ctx context.Context, c comptes.Compte) (string, error) {
	// Le secret d'un autre compte (mot de passe) ne part jamais chez
	// Microsoft a la place d'un jeton de rafraichissement.
	if c.Fournisseur() != comptes.FournisseurMicrosoft {
		return "", errors.New("compte sans connexion Microsoft")
	}
	a.muJetonsMS.Lock()
	defer a.muJetonsMS.Unlock()
	cle := secrets.Cle{ID: c.ID, Adresse: c.Adresse}
	ancien, err := secrets.Lire(cle)
	if err != nil {
		return "", err
	}
	j, err := a.reglagesMS().Rafraichir(ctx, ancien)
	if err != nil {
		return "", err
	}
	if j.Rafraichissement != ancien {
		if err := secrets.Ecrire(cle, j.Rafraichissement); err != nil {
			journaliserCoffre(c.ID, err)
			return "", fmt.Errorf("coffre du systeme : %w", err)
		}
	}
	return j.Acces, nil
}

func (a *App) controlerBoiteMS(adresse, jeton string) ResultatTestMS {
	ctx, annuler := context.WithTimeout(a.contexte(), 90*time.Second)
	defer annuler()
	b, err := microsoft.Tester(ctx, microsoft.OptionsBoite{Adresse: adresse, Jeton: jeton, Connecter: a.connecterIMAP})
	if err != nil {
		log.Printf("microsoft : controle de la boite en echec : %s", codeErreurMS(err))
		return ResultatTestMS{Code: codeErreurMS(err), Detail: err.Error()}
	}
	journaliserBoiteMS(b)
	return ResultatTestMS{OK: true, Messages: b.Messages, Dossiers: b.Dossiers, Capacites: b.Capacites}
}

// journaliserBoiteMS note le diagnostic d'une boite Outlook : capacites du
// serveur, role, attributs et taille de chaque dossier. Le nom n'est note que
// pour les dossiers reconnus (boite de reception, corbeille...) ; ceux que la
// personne a crees restent anonymes.
func journaliserBoiteMS(b microsoft.Bilan) {
	log.Printf("microsoft : boite controlee, %d messages dans %d dossiers ; capacites : %s", b.Messages, len(b.Dossiers), strings.Join(b.Capacites, " "))
	for _, d := range b.Dossiers {
		nom := "(sans role)"
		if d.Role != microsoft.RoleAutre {
			nom = strconv.Quote(d.Nom)
		}
		log.Printf("microsoft : dossier %s role=%q attributs=%v messages=%d carte=%v", nom, d.Role, d.Attributs, d.Messages, d.Compte)
	}
}
