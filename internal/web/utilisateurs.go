package web

// Les personnes qui utilisent ce serveur. L'administrateur vient des
// variables du conteneur et n'est pas dans ce registre ; les autres y sont,
// creees par lui. Aucun mot de passe n'y figure : seulement son empreinte
// (PBKDF2-HMAC-SHA256, sel propre a chaque personne).

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// IDAdmin : identifiant interne de l'administrateur. Ceux des autres
	// personnes sont tires au hasard (12 chiffres hexadecimaux) et ne
	// peuvent donc pas le valoir.
	IDAdmin = "admin"
	// UtilisateursMax : personnes en plus de l'administrateur. Chacune a son
	// moteur et sa synchro automatique : le serveur est prevu pour un foyer
	// ou un petit groupe.
	UtilisateursMax     = 10
	fichierUtilisateurs = "utilisateurs.json"
	tailleSel           = 16
	tailleHache         = 32
)

// iterationsMotDePasse : cout de l'empreinte d'un mot de passe (une fraction
// de seconde par essai). Variable pour les seuls tests.
var iterationsMotDePasse = 600_000

var (
	// ErrIdentifiantInvalide : identifiant vide, trop long, ou avec autre
	// chose que des lettres sans accent, des chiffres et . _ @ -
	ErrIdentifiantInvalide = errors.New("identifiant invalide")
	// ErrIdentifiantPris : deja celui d'une autre personne ou de
	// l'administrateur (sans tenir compte des majuscules).
	ErrIdentifiantPris = errors.New("identifiant deja pris")
	// ErrTropDUtilisateurs : UtilisateursMax atteint.
	ErrTropDUtilisateurs = errors.New("nombre maximal d'utilisateurs atteint")
	// ErrUtilisateurInconnu : aucune personne de cet identifiant interne.
	ErrUtilisateurInconnu = errors.New("utilisateur inconnu")
	// ErrMotDePasseIdentique : le nouveau mot de passe est l'ancien.
	ErrMotDePasseIdentique = errors.New("nouveau mot de passe identique a l'ancien")

	formeIdentifiant = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)
	formeID          = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

// IDValide dit si id a la forme d'un identifiant interne du registre (il sert
// de nom de dossier : rien d'autre n'est accepte).
func IDValide(id string) bool { return formeID.MatchString(id) }

// utilisateur : une personne du registre.
type utilisateur struct {
	ID          string `json:"id"`
	Identifiant string `json:"identifiant"`
	Sel         string `json:"sel"`
	Hache       string `json:"hache"`
	Iterations  int    `json:"iterations"`
	Cree        int64  `json:"cree"`
	Actif       bool   `json:"actif"`
	// Provisoire : mot de passe choisi par l'administrateur, a remplacer a
	// la premiere connexion.
	Provisoire bool `json:"provisoire,omitempty"`
	// Connexion : derniere connexion reussie.
	Connexion int64 `json:"connexion,omitempty"`
	// Supprime : personne retiree dont les donnees n'ont pas encore pu etre
	// effacees. Elle ne peut plus se connecter ; l'effacement est retente.
	Supprime bool `json:"supprime,omitempty"`
}

type registre struct {
	mu         sync.Mutex
	chemin     string
	admin      string // identifiant de l'administrateur, reserve
	liste      []*utilisateur
	maintenant func() time.Time
}

// hacher : l'empreinte d'un mot de passe.
func hacher(motDePasse string, sel []byte, iterations int) []byte {
	h, err := pbkdf2.Key(sha256.New, motDePasse, sel, iterations, tailleHache)
	if err != nil {
		// Parametres fixes et valides : n'arrive pas. Une empreinte que rien
		// n'egale vaut mieux qu'une empreinte vide.
		h = make([]byte, tailleHache)
		_, _ = rand.Read(h)
	}
	return h
}

func nouveauSel() ([]byte, error) {
	sel := make([]byte, tailleSel)
	_, err := rand.Read(sel)
	return sel, err
}

// ouvrirRegistre relit les personnes gardees dans dossier. Un registre
// illisible est une erreur : repartir d'un registre vide ferait passer les
// donnees des personnes pour celles de personne.
func ouvrirRegistre(dossier, identifiantAdmin string, maintenant func() time.Time) (*registre, error) {
	r := &registre{chemin: filepath.Join(dossier, fichierUtilisateurs), admin: identifiantAdmin, maintenant: maintenant}
	brut, err := os.ReadFile(r.chemin)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	var lu struct {
		Utilisateurs []*utilisateur `json:"utilisateurs"`
	}
	if err := json.Unmarshal(brut, &lu); err != nil {
		return nil, fmt.Errorf("%s illisible : %w", fichierUtilisateurs, err)
	}
	vus := map[string]bool{}
	for _, u := range lu.Utilisateurs {
		if u == nil {
			return nil, fmt.Errorf("%s : entree invalide", fichierUtilisateurs)
		}
		sel, errS := base64.StdEncoding.DecodeString(u.Sel)
		hache, errH := base64.StdEncoding.DecodeString(u.Hache)
		if !IDValide(u.ID) || vus[u.ID] || !formeIdentifiant.MatchString(u.Identifiant) ||
			errS != nil || errH != nil || len(sel) < tailleSel || len(hache) != tailleHache || u.Iterations < 1000 {
			return nil, fmt.Errorf("%s : entree invalide", fichierUtilisateurs)
		}
		vus[u.ID] = true
	}
	r.liste = lu.Utilisateurs
	return r, nil
}

// ecrire range le registre (r.mu tenu).
func (r *registre) ecrire() error {
	brut, err := json.MarshalIndent(struct {
		Utilisateurs []*utilisateur `json:"utilisateurs"`
	}{r.liste}, "", "  ")
	if err != nil {
		return err
	}
	return ecrireAtomique(r.chemin, brut)
}

// trouver rend la personne de cet identifiant interne (r.mu tenu).
func (r *registre) trouver(id string) *utilisateur {
	for _, u := range r.liste {
		if u.ID == id {
			return u
		}
	}
	return nil
}

// parID rend une copie de la personne. Faux : inconnue.
func (r *registre) parID(id string) (utilisateur, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u := r.trouver(id); u != nil {
		return *u, true
	}
	return utilisateur{}, false
}

// parIdentifiant rend la personne qui se connecte sous cet identifiant, a la
// lettre pres. Faux : inconnue, ou retiree.
func (r *registre) parIdentifiant(identifiant string) (utilisateur, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.liste {
		if !u.Supprime && subtle.ConstantTimeCompare([]byte(u.Identifiant), []byte(identifiant)) == 1 {
			return *u, true
		}
	}
	return utilisateur{}, false
}

// lister rend les personnes, de la plus ancienne a la plus recente.
func (r *registre) lister() []utilisateur {
	r.mu.Lock()
	defer r.mu.Unlock()
	liste := make([]utilisateur, 0, len(r.liste))
	for _, u := range r.liste {
		liste = append(liste, *u)
	}
	sort.SliceStable(liste, func(i, j int) bool { return liste[i].Cree < liste[j].Cree })
	return liste
}

// creer ajoute une personne, avec un mot de passe provisoire.
func (r *registre) creer(identifiant, motDePasse string) (utilisateur, error) {
	if !formeIdentifiant.MatchString(identifiant) {
		return utilisateur{}, ErrIdentifiantInvalide
	}
	if utf8.RuneCountInString(motDePasse) < MotDePasseMin {
		return utilisateur{}, ErrMotDePasseCourt
	}
	sel, err := nouveauSel()
	if err != nil {
		return utilisateur{}, err
	}
	brut := make([]byte, 6)
	if _, err := rand.Read(brut); err != nil {
		return utilisateur{}, err
	}
	// L'empreinte se calcule hors verrou : elle prend une fraction de seconde.
	iterations := iterationsMotDePasse
	hache := hacher(motDePasse, sel, iterations)
	r.mu.Lock()
	defer r.mu.Unlock()
	if strings.EqualFold(identifiant, r.admin) {
		return utilisateur{}, ErrIdentifiantPris
	}
	presents := 0
	for _, u := range r.liste {
		if strings.EqualFold(u.Identifiant, identifiant) {
			return utilisateur{}, ErrIdentifiantPris
		}
		if !u.Supprime {
			presents++
		}
	}
	if presents >= UtilisateursMax {
		return utilisateur{}, ErrTropDUtilisateurs
	}
	u := &utilisateur{
		ID: hex.EncodeToString(brut), Identifiant: identifiant, Sel: base64.StdEncoding.EncodeToString(sel),
		Hache: base64.StdEncoding.EncodeToString(hache), Iterations: iterations, Cree: r.maintenant().Unix(), Actif: true, Provisoire: true,
	}
	if r.trouver(u.ID) != nil {
		return utilisateur{}, errors.New("identifiant interne deja pris")
	}
	r.liste = append(r.liste, u)
	if err := r.ecrire(); err != nil {
		r.liste = r.liste[:len(r.liste)-1]
		return utilisateur{}, err
	}
	return *u, nil
}

// definirMotDePasse remplace le mot de passe de la personne. provisoire : il
// vient de l'administrateur et devra etre remplace a la connexion suivante.
// Un mot de passe choisi par la personne doit differer du precedent.
func (r *registre) definirMotDePasse(id, motDePasse string, provisoire bool) error {
	if utf8.RuneCountInString(motDePasse) < MotDePasseMin {
		return ErrMotDePasseCourt
	}
	ancien, ok := r.parID(id)
	if !ok || ancien.Supprime {
		return ErrUtilisateurInconnu
	}
	if !provisoire && ancien.correspond(motDePasse) {
		return ErrMotDePasseIdentique
	}
	sel, err := nouveauSel()
	if err != nil {
		return err
	}
	iterations := iterationsMotDePasse
	hache := hacher(motDePasse, sel, iterations)
	r.mu.Lock()
	defer r.mu.Unlock()
	u := r.trouver(id)
	if u == nil || u.Supprime {
		return ErrUtilisateurInconnu
	}
	avant := *u
	u.Sel, u.Hache = base64.StdEncoding.EncodeToString(sel), base64.StdEncoding.EncodeToString(hache)
	u.Iterations, u.Provisoire = iterations, provisoire
	if err := r.ecrire(); err != nil {
		*u = avant
		return err
	}
	return nil
}

// correspond dit si motDePasse est celui de la personne.
func (u utilisateur) correspond(motDePasse string) bool {
	sel, errS := base64.StdEncoding.DecodeString(u.Sel)
	attendu, errH := base64.StdEncoding.DecodeString(u.Hache)
	if errS != nil || errH != nil {
		return false
	}
	return subtle.ConstantTimeCompare(hacher(motDePasse, sel, u.Iterations), attendu) == 1
}

// modifier applique change a la personne et range le registre.
func (r *registre) modifier(id string, change func(*utilisateur)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u := r.trouver(id)
	if u == nil {
		return ErrUtilisateurInconnu
	}
	avant := *u
	change(u)
	if err := r.ecrire(); err != nil {
		*u = avant
		return err
	}
	return nil
}

// retirer ote la personne du registre (ses donnees sont effacees).
func (r *registre) retirer(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, u := range r.liste {
		if u.ID == id {
			avant := r.liste
			r.liste = append(append([]*utilisateur{}, r.liste[:i]...), r.liste[i+1:]...)
			if err := r.ecrire(); err != nil {
				r.liste = avant
				return err
			}
			return nil
		}
	}
	return ErrUtilisateurInconnu
}
