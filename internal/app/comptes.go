package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime"
	"strings"
	"time"

	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/generique"
	"github.com/louis49/purgatorius/internal/historique"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/store"
	"github.com/louis49/purgatorius/internal/synchro"
)

// CompteVue : un compte tel que l'IHM l'affiche (jamais de secret).
type CompteVue struct {
	ID              string `json:"id"`
	Nom             string `json:"nom"`
	Adresse         string `json:"adresse"`
	Couleur         string `json:"couleur"`
	Fournisseur     string `json:"fournisseur"` // "gmail", "microsoft" ou "imap"
	SynchroComplete bool   `json:"synchroComplete"`
	DerniereSynchro string `json:"derniereSynchro"` // RFC 3339, vide si jamais
	// Hote : serveur d'une boite IMAP generique ("" sinon).
	Hote string `json:"hote"`
	// LectureSeule : rien ne peut etre ecrit dans cette boite (boite IMAP
	// generique dont le serveur ne permet pas les ecritures, ou pas encore
	// synchronisee) ; l'IHM n'y propose aucune ecriture.
	LectureSeule bool `json:"lectureSeule"`
}

// EtatApp : ce dont l'IHM a besoin au lancement.
type EtatApp struct {
	Comptes     []CompteVue `json:"comptes"`
	Actif       string      `json:"actif"`
	Langue      string      `json:"langue"`
	Version     string      `json:"version"`
	CoffreRepli bool        `json:"coffreRepli"` // Linux sans coffre : secrets en fichier 0600
	Systeme     string      `json:"systeme"`     // runtime.GOOS : nomme le coffre dans les textes
	SynchroAuto bool        `json:"synchroAuto"` // synchro automatique (voir synchro_auto.go)
	// Reglages de l'ecran Administration, tels qu'ils s'appliquent.
	Reglages comptes.Reglages `json:"reglages"`
	Erreur   string           `json:"erreur"` // registre illisible, par exemple
}

func vue(c comptes.Compte) CompteVue {
	v := CompteVue{ID: c.ID, Nom: c.Nom, Adresse: c.Adresse, Couleur: c.Couleur, Fournisseur: c.Fournisseur(), SynchroComplete: c.SynchroComplete}
	if c.Fournisseur() == comptes.FournisseurIMAP {
		v.Hote, v.LectureSeule = c.Hote, !c.Ecritures
	}
	if c.DerniereSynchro != nil {
		v.DerniereSynchro = c.DerniereSynchro.Format(time.RFC3339)
	}
	return v
}

// Etat renvoie les comptes, le compte actif et la langue.
func (a *App) Etat() EtatApp {
	e := EtatApp{Version: a.version, Comptes: []CompteVue{}, CoffreRepli: secrets.Repli(), Systeme: runtime.GOOS}
	r, err := comptes.Lire()
	if err != nil {
		e.Erreur = err.Error()
		return e
	}
	for _, c := range r.Comptes {
		e.Comptes = append(e.Comptes, vue(c))
	}
	e.Actif, e.Langue, e.SynchroAuto = r.Actif, r.Langue, !r.SynchroManuelle
	e.Reglages = r.Reglages.Effectifs()
	if _, ok := r.Compte(e.Actif); !ok && len(r.Comptes) > 0 {
		e.Actif = r.Comptes[0].ID
	}
	return e
}

// ResultatTest : issue d'un test de connexion.
type ResultatTest struct {
	OK       bool   `json:"ok"`
	Messages int    `json:"messages"`
	Code     string `json:"code"`   // voir synchro.CodeErreur
	Detail   string `json:"detail"` // texte du serveur, jamais le mot de passe
}

// TesterConnexion verifie l'adresse et le mot de passe d'application, en
// lecture seule, et compte les messages de « Tous les messages ».
func (a *App) TesterConnexion(adresse, motDePasse string) ResultatTest {
	adresse = comptes.NormaliserAdresse(adresse)
	if !comptes.AdresseValide(adresse) {
		return ResultatTest{Code: "adresse_invalide"}
	}
	ctx, annuler := context.WithTimeout(a.contexte(), 45*time.Second)
	defer annuler()
	n, err := synchro.Tester(ctx, synchro.Options{Adresse: adresse, MotDePasse: motDePasse, Connecter: a.connecterIMAP})
	if err != nil {
		return ResultatTest{Code: synchro.CodeErreur(err), Detail: err.Error()}
	}
	return ResultatTest{OK: true, Messages: n}
}

// ChangerMotDePasse remplace le mot de passe d'un compte : mot de passe
// d'application d'un compte Gmail (par exemple apres sa revocation : Google
// les revoque quand le mot de passe du compte change), mot de passe de la
// boite pour un compte IMAP generique. Le nouveau est d'abord teste aupres du
// serveur du compte, en lecture seule ; il n'est enregistre que si le test
// reussit. Une synchro en cours (avec l'ancien) est arretee : la suivante
// prendra le nouveau.
func (a *App) ChangerMotDePasse(id, motDePasse string) ResultatTest {
	r, err := comptes.Lire()
	if err != nil {
		return ResultatTest{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	c, ok := r.Compte(id)
	if !ok {
		return ResultatTest{Code: synchro.ErreurAutre, Detail: "compte inconnu"}
	}
	var mdp string
	var res ResultatTest
	switch c.Fournisseur() {
	case comptes.FournisseurGmail:
		// Les espaces d'un mot de passe d'application ne sont que de
		// l'affichage.
		if mdp = strings.ReplaceAll(motDePasse, " ", ""); mdp == "" {
			return ResultatTest{Code: synchro.ErreurAuthentification}
		}
		res = a.TesterConnexion(c.Adresse, mdp)
	case comptes.FournisseurIMAP:
		// Le mot de passe d'une boite est pris tel quel, espaces compris.
		mdp = motDePasse
		t := a.controlerBoiteIMAP(c.IdentifiantIMAP(), mdp, c.Hote, c.Port)
		res = ResultatTest{OK: t.OK, Messages: t.Messages, Code: t.Code, Detail: t.Detail}
	default:
		return ResultatTest{Code: synchro.ErreurAutre, Detail: "ce compte n'a pas de mot de passe"}
	}
	if !res.OK {
		return res
	}
	if err := a.arreterSynchro(id, 10*time.Second); err != nil {
		return ResultatTest{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	if err := secrets.Ecrire(secrets.Cle{ID: id, Adresse: c.Adresse}, mdp); err != nil {
		journaliserCoffre(id, err)
		return ResultatTest{Code: "coffre", Detail: err.Error()}
	}
	a.noterMotDePasseRefuse(id, false)
	return res
}

// journaliserCoffre note un refus du coffre du systeme, avec son diagnostic
// (voir secrets.Diagnostic) : l'erreur n'est sinon visible que dans
// l'interface. Ni adresse ni secret : l'identifiant du compte seulement.
func journaliserCoffre(id string, err error) {
	if d := secrets.Diagnostic(); d != "" {
		log.Printf("compte %s : mot de passe refuse par le coffre du systeme : %v (%s)", id, err, d)
		return
	}
	log.Printf("compte %s : mot de passe refuse par le coffre du systeme : %v", id, err)
}

// NouveauCompte : saisie du formulaire de creation de profil.
type NouveauCompte struct {
	Nom     string `json:"nom"`
	Adresse string `json:"adresse"`
	Couleur string `json:"couleur"`
	// MotDePasse d'application (Gmail) ou de la boite (IMAP generique). Vide
	// pour un compte Microsoft, dont le secret vient de la connexion qui
	// vient d'aboutir.
	MotDePasse string `json:"motDePasse"`
	// Fournisseur : "gmail" (ou vide), "microsoft" ou "imap".
	Fournisseur string `json:"fournisseur"`
	// Boite IMAP generique : serveur (port 0 : 993) et identifiant de
	// connexion (vide : l'adresse).
	Hote        string `json:"hote"`
	Port        int    `json:"port"`
	Identifiant string `json:"identifiant"`
}

// AjouterCompte range le secret dans le coffre (mot de passe d'application
// pour Gmail, jeton de rafraichissement pour Microsoft, mot de passe de la
// boite pour IMAP), enregistre le compte (ou met a jour un compte de meme
// adresse) et en fait le compte actif.
func (a *App) AjouterCompte(n NouveauCompte) (CompteVue, error) {
	adresse := comptes.NormaliserAdresse(n.Adresse)
	if !comptes.AdresseValide(adresse) {
		return CompteVue{}, errors.New("adresse invalide")
	}
	if !comptes.CouleurValide(n.Couleur) {
		n.Couleur = "#60A5FA" // bleu de la palette « Bonbon »
	}
	nom := strings.TrimSpace(n.Nom)
	if nom == "" {
		nom = adresse
	}
	mode, secret := comptes.ModeMotDePasseApp, strings.ReplaceAll(n.MotDePasse, " ", "")
	hote, port, identifiant := "", 0, ""
	switch n.Fournisseur {
	case "", comptes.FournisseurGmail:
		if secret == "" {
			return CompteVue{}, errors.New("mot de passe d'application vide")
		}
	case comptes.FournisseurMicrosoft:
		j := a.jetonsEnAttente(adresse)
		if j == nil {
			return CompteVue{}, errors.New("connexion Microsoft absente ou abandonnee")
		}
		mode, secret = comptes.ModeOAuthMicrosoft, j.Rafraichissement
	case comptes.FournisseurIMAP:
		// Le mot de passe d'une boite est garde tel qu'il a ete saisi,
		// espaces compris.
		if n.MotDePasse == "" {
			return CompteVue{}, errors.New("mot de passe vide")
		}
		var err error
		if hote, port, err = generique.ValiderServeur(n.Hote, n.Port); err != nil {
			return CompteVue{}, err
		}
		if identifiant = strings.TrimSpace(n.Identifiant); identifiant == adresse {
			identifiant = ""
		}
		mode, secret = comptes.ModeMotDePasseIMAP, n.MotDePasse
	default:
		return CompteVue{}, errors.New("fournisseur de messagerie inconnu")
	}
	id := comptes.ID(adresse)
	if err := secrets.Ecrire(secrets.Cle{ID: id, Adresse: adresse}, secret); err != nil {
		journaliserCoffre(id, err)
		return CompteVue{}, fmt.Errorf("coffre du systeme : %w", err)
	}
	var cv CompteVue
	_, err := comptes.Modifier(func(r *comptes.Registre) error {
		if c, ok := r.Compte(id); ok {
			c.Nom, c.Couleur, c.Mode = nom, n.Couleur, mode
			if c.Hote != hote || c.Port != port {
				// Autre serveur : ce que l'ancien permettait ne vaut plus,
				// la prochaine synchro le dira.
				c.Ecritures = false
			}
			c.Hote, c.Port, c.Identifiant = hote, port, identifiant
			cv = vue(*c)
		} else {
			c := comptes.Compte{ID: id, Nom: nom, Adresse: adresse, Couleur: n.Couleur, Mode: mode, CreeLe: time.Now().UTC(),
				Hote: hote, Port: port, Identifiant: identifiant}
			r.Comptes = append(r.Comptes, c)
			cv = vue(c)
		}
		r.Actif = id
		return nil
	})
	if err == nil && mode == comptes.ModeOAuthMicrosoft {
		a.AnnulerConnexionMicrosoft() // la connexion a servi : ses jetons quittent la memoire
		a.oublierApercu(id)           // compte reconnecte : l'ancien jeton d'acces aussi
	}
	if err == nil {
		a.noterMotDePasseRefuse(id, false) // nouveau mot de passe : la synchro automatique reprend
	}
	return cv, err
}

// ModifierCompte change le nom affiche et la couleur d'un compte. Un nom vide
// redevient l'adresse ; une couleur invalide est refusee.
func (a *App) ModifierCompte(id, nom, couleur string) (CompteVue, error) {
	if !comptes.CouleurValide(couleur) {
		return CompteVue{}, errors.New("couleur invalide")
	}
	nom = strings.TrimSpace(nom)
	var cv CompteVue
	_, err := comptes.Modifier(func(r *comptes.Registre) error {
		c, ok := r.Compte(id)
		if !ok {
			return errors.New("compte inconnu")
		}
		if nom == "" {
			nom = c.Adresse
		}
		c.Nom, c.Couleur = nom, couleur
		cv = vue(*c)
		return nil
	})
	return cv, err
}

// ChoisirCompte fait de id le compte actif.
func (a *App) ChoisirCompte(id string) error {
	_, err := comptes.Modifier(func(r *comptes.Registre) error {
		if _, ok := r.Compte(id); !ok {
			return errors.New("compte inconnu")
		}
		r.Actif = id
		return nil
	})
	return err
}

// DefinirLangue memorise la langue de l'interface ("fr" ou "en").
func (a *App) DefinirLangue(langue string) error {
	if langue != "fr" && langue != "en" {
		return errors.New("langue non prise en charge")
	}
	_, err := comptes.Modifier(func(r *comptes.Registre) error { r.Langue = langue; return nil })
	return err
}

// SupprimerCompte arrete sa synchro (et attend qu'elle ait fini : elle
// pourrait recreer le cache ou, sous Windows, en bloquer l'effacement), efface
// son secret, puis son cache et ses donnees, et le retire du registre. Dans
// cet ordre : un echec ne detruit jamais le Purgatoire (travail de
// l'utilisateur, non re-derivable) avant que le secret ne soit efface, et
// chaque etape tolere ce qui est deja absent, si bien qu'un nouvel essai
// reprend la ou le precedent s'est arrete. Pendant la suppression, rien ne
// peut rouvrir le compte (verifierCompte). Rien n'est modifie dans Gmail.
func (a *App) SupprimerCompte(id string) error {
	// La vue « spam et corbeille » d'un compte Gmail n'est pas un compte : elle
	// part avec le sien.
	if _, ok := comptes.ParentRebut(id); ok {
		return errors.New("compte inconnu")
	}
	rebut := comptes.IDRebut(id)
	a.mu.Lock()
	if a.suppressions[id] {
		a.mu.Unlock()
		return errSuppression
	}
	if a.corbeilles[id] != nil {
		a.mu.Unlock()
		return errCorbeilleEnCours
	}
	a.suppressions[id] = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.suppressions, id)
		a.mu.Unlock()
	}()
	if err := a.arreterSynchro(id, 10*time.Second); err != nil {
		return err
	}
	// Sa vue « spam et corbeille » (compte Gmail) : synchro arretee, lectures
	// en cours oubliees. Sans objet, et sans effet, pour un autre compte.
	if err := a.arreterSynchro(rebut, 10*time.Second); err != nil {
		return err
	}
	a.oublierApercu(rebut)
	a.OublierRechercheTexte(rebut)
	a.fermerLecteur(rebut)
	a.oublierApercu(id)
	a.OublierRechercheTexte(id)
	a.oublierDesinscriptions(id)
	a.oublierSynchroAuto(id)
	a.oublierBlocages(id)
	if _, err := historique.OublierCompte(id); err != nil {
		log.Printf("historique : actions du compte %s non retirees (%v)", id, err)
	}
	a.fermerLecteur(id)
	r, err := comptes.Lire()
	if err != nil {
		return err
	}
	c, ok := r.Compte(id)
	if !ok {
		return errors.New("compte inconnu")
	}
	if err := a.supprimerSecret(secrets.Cle{ID: id, Adresse: c.Adresse}); err != nil {
		return fmt.Errorf("coffre du systeme : %w", err)
	}
	for _, d := range []string{"cache/comptes/" + id, "travail/comptes/" + id, "cache/comptes/" + rebut, "travail/comptes/" + rebut} {
		if err := store.RemoveDir(d); err != nil {
			return err
		}
	}
	_, err = comptes.Modifier(func(r *comptes.Registre) error {
		reste := r.Comptes[:0]
		for _, x := range r.Comptes {
			if x.ID != id {
				reste = append(reste, x)
			}
		}
		r.Comptes = reste
		if r.Actif == id {
			r.Actif = ""
			if len(reste) > 0 {
				r.Actif = reste[0].ID
			}
		}
		return nil
	})
	return err
}

func (a *App) contexte() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}
