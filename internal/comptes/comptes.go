// Package comptes tient le registre des comptes (travail/comptes.json) : nom
// affiche, adresse, couleur, mode de connexion, serveur d'une boite IMAP
// generique, etat de la synchro, compte actif et langue. Aucun secret ici : les
// mots de passe et les jetons sont dans le coffre du systeme (package secrets).
package comptes

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/louis49/purgatorius/internal/store"
)

const fichier = "travail/comptes.json"

// ModeMotDePasseApp : connexion IMAP par mot de passe d'application (Gmail ;
// OAuth Google viendra plus tard).
const ModeMotDePasseApp = "mot_de_passe_app"

// ModeOAuthMicrosoft : boite Outlook.com (Outlook, Hotmail, Live), connexion
// IMAP par jeton OAuth. Le secret du coffre est alors le jeton de
// rafraichissement (paquet microsoft).
const ModeOAuthMicrosoft = "oauth_microsoft"

// ModeMotDePasseIMAP : boite IMAP generique (Orange, Free, Infomaniak, autre
// serveur), connexion par identifiant et mot de passe sur le serveur du
// compte (Hote, Port). Le secret du coffre est le mot de passe de la boite.
const ModeMotDePasseIMAP = "mot_de_passe_imap"

// Fournisseurs de messagerie.
const (
	FournisseurGmail     = "gmail"
	FournisseurMicrosoft = "microsoft"
	FournisseurIMAP      = "imap"
)

// Compte : un compte de messagerie connu de l'application.
type Compte struct {
	ID              string     `json:"id"`
	Nom             string     `json:"nom"`
	Adresse         string     `json:"adresse"`
	Couleur         string     `json:"couleur"`
	Mode            string     `json:"mode"`
	CreeLe          time.Time  `json:"cree_le"`
	SynchroComplete bool       `json:"synchro_complete"`
	DerniereSynchro *time.Time `json:"derniere_synchro,omitempty"`
	// Boite IMAP generique : son serveur (TLS implicite) et l'identifiant de
	// connexion quand ce n'est pas l'adresse. Vides pour Gmail et Outlook.
	Hote        string `json:"hote,omitempty"`
	Port        int    `json:"port,omitempty"`
	Identifiant string `json:"identifiant,omitempty"`
	// Ecritures : boite IMAP generique dont le serveur permet d'ecrire sans
	// rien supposer (il designe lui-meme sa corbeille, sait deplacer et
	// supprimer des messages precis), d'apres la derniere synchro. Faux : la
	// boite reste en lecture seule. Sans objet pour Gmail et Outlook.
	Ecritures bool `json:"ecritures,omitempty"`
	// Rebut, Parent : vue « spam et corbeille » d'un compte Gmail (Registre.Vue),
	// jamais enregistree. Parent : le compte Gmail dont elle derive, qui
	// detient le mot de passe d'application.
	Rebut  bool   `json:"-"`
	Parent string `json:"-"`
}

// Fournisseur de la boite, deduit du mode de connexion (un compte d'avant
// Outlook, sans autre mode que le mot de passe d'application, est un Gmail).
func (c Compte) Fournisseur() string {
	switch c.Mode {
	case ModeOAuthMicrosoft:
		return FournisseurMicrosoft
	case ModeMotDePasseIMAP:
		return FournisseurIMAP
	}
	return FournisseurGmail
}

// ADossiers : la boite se lit dossier par dossier (Outlook, IMAP generique),
// et non par « Tous les messages » comme Gmail.
func (c Compte) ADossiers() bool { return c.Fournisseur() != FournisseurGmail }

// IdentifiantIMAP : identifiant de connexion d'une boite IMAP generique,
// l'adresse quand aucun autre n'a ete saisi.
func (c Compte) IdentifiantIMAP() string {
	if c.Identifiant != "" {
		return c.Identifiant
	}
	return c.Adresse
}

// Registre : contenu de travail/comptes.json.
type Registre struct {
	Comptes []Compte `json:"comptes"`
	Actif   string   `json:"actif,omitempty"`
	Langue  string   `json:"langue,omitempty"`
	// SynchroManuelle : la synchro automatique (toutes les heures) est
	// coupee. Absente d'un registre d'avant : la synchro automatique est
	// active par defaut.
	SynchroManuelle bool `json:"synchro_manuelle,omitempty"`
	// Reglages de l'ecran Administration (voir reglages.go). Absents d'un
	// registre d'avant : les valeurs par defaut.
	Reglages Reglages `json:"reglages,omitzero"`
	// HistoriqueRepris : le journal des blocages d'avant l'historique des
	// actions y a deja ete recopie (une seule fois).
	HistoriqueRepris bool `json:"historique_repris,omitempty"`
	// SignalSpam : identifiant du compte Signal Spam de la personne, pour
	// signaler des messages ("" : aucun). Son mot de passe est au coffre.
	SignalSpam string `json:"signal_spam,omitempty"`
}

// Compte renvoie le compte d'identifiant id, tel qu'il est enregistre.
func (r *Registre) Compte(id string) (*Compte, bool) {
	for i := range r.Comptes {
		if r.Comptes[i].ID == id {
			return &r.Comptes[i], true
		}
	}
	return nil, false
}

// Vue « spam et corbeille » d'un compte Gmail. Gmail ne range pas son spam et
// sa corbeille dans « Tous les messages » : ils se lisent a part, dans les deux
// dossiers que le serveur designe. L'application les traite comme une petite
// boite a dossiers en lecture seule, sur le serveur de Gmail, avec le mot de
// passe d'application du compte : un compte derive, que rien n'enregistre,
// dont l'identifiant est celui du compte Gmail suivi de SuffixeRebut. Son
// cache est a part ; celui du compte Gmail n'en sait rien.
const (
	SuffixeRebut = "-rebut"
	// HoteRebut : serveur IMAP de Gmail (imap.HoteGmail).
	HoteRebut = "imap.gmail.com"
)

// IDRebut : identifiant de la vue « spam et corbeille » du compte Gmail id.
func IDRebut(id string) string { return id + SuffixeRebut }

// ParentRebut : le compte dont id serait la vue « spam et corbeille ». ok vaut
// faux si id n'a pas la forme d'une telle vue.
func ParentRebut(id string) (parent string, ok bool) {
	parent, ok = strings.CutSuffix(id, SuffixeRebut)
	return parent, ok && parent != ""
}

// Vue rend le compte id tel que les lectures le voient : un compte enregistre,
// ou la vue « spam et corbeille » d'un compte Gmail enregistre. Une copie : la
// modifier ne change rien au registre. Ce qui gere les comptes (ajout,
// renommage, suppression, compte actif, ecritures) passe par Compte et ne
// connait donc pas ces vues.
func (r *Registre) Vue(id string) (Compte, bool) {
	if c, ok := r.Compte(id); ok {
		return *c, true
	}
	parent, ok := ParentRebut(id)
	if !ok {
		return Compte{}, false
	}
	c, ok := r.Compte(parent)
	if !ok || c.Fournisseur() != FournisseurGmail {
		return Compte{}, false
	}
	return Compte{
		ID: id, Nom: c.Nom, Adresse: c.Adresse, Couleur: c.Couleur, CreeLe: c.CreeLe,
		SynchroComplete: c.SynchroComplete, DerniereSynchro: c.DerniereSynchro,
		Mode: ModeMotDePasseIMAP, Hote: HoteRebut, Port: 993,
		Rebut: true, Parent: parent,
	}, true
}

var mu sync.Mutex

// NormaliserAdresse : adresse sans espaces, en minuscules.
func NormaliserAdresse(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// ID : identifiant d'un compte, 12 premiers caracteres hexadecimaux du SHA-256
// de l'adresse normalisee. Deterministe (un compte supprime puis rajoute
// retrouve son dossier) et sans l'adresse en clair dans les noms de fichiers.
func ID(adresse string) string {
	s := sha256.Sum256([]byte(NormaliserAdresse(adresse)))
	return hex.EncodeToString(s[:])[:12]
}

var (
	reAdresse = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	reCouleur = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// AdresseValide : forme minimale d'une adresse e-mail.
func AdresseValide(s string) bool { return reAdresse.MatchString(NormaliserAdresse(s)) }

// CouleurValide : couleur hexadecimale #rrggbb.
func CouleurValide(s string) bool { return reCouleur.MatchString(s) }

// Lire renvoie le registre (vide s'il n'existe pas encore).
func Lire() (Registre, error) {
	mu.Lock()
	defer mu.Unlock()
	return lire()
}

func lire() (Registre, error) {
	var r Registre
	data, err := store.Load(fichier)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, fmt.Errorf("registre des comptes illisible : %w", err)
	}
	return r, nil
}

// Modifier applique fn au registre sous verrou puis l'ecrit (atomiquement). Un
// registre present mais indecodable n'est JAMAIS reecrit : on y perdrait les
// autres comptes. Si fn renvoie une erreur, rien n'est ecrit.
func Modifier(fn func(*Registre) error) (Registre, error) {
	mu.Lock()
	defer mu.Unlock()
	r, err := lire()
	if err != nil {
		return r, err
	}
	if err := fn(&r); err != nil {
		return r, err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return r, err
	}
	return r, store.Save(fichier, data)
}
