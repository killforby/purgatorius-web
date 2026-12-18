// Package historique tient le journal des actions de l'application dans les
// boites : ce qui a ete mis a la corbeille, supprime, deplace au courrier
// indesirable, les demandes de desinscription envoyees, les expediteurs
// bloques. Il sert a l'ecran Administration.
//
// Le journal est un fichier du dossier de donnees, une action par ligne
// (JSON), ecrit a la suite. Il ne garde ni objet de message ni adresse de
// site : pour une suppression, un nombre et une taille ; pour une
// desinscription ou un blocage, l'adresse de l'expediteur. Rien n'en sort.
package historique

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/louis49/purgatorius/internal/store"
)

// Fichier : chemin du journal, relatif au dossier de donnees.
const Fichier = "historique.jsonl"

// LignesMax borne le journal, quelle que soit la duree de conservation : les
// lignes les plus anciennes partent d'abord.
const LignesMax = 5000

// Actions notees.
const (
	Corbeille          = "corbeille"           // messages mis a la corbeille de la boite
	VidageCorbeille    = "vidage_corbeille"    // corbeille videe (suppression definitive)
	Indesirables       = "indesirables"        // messages choisis mis au courrier indesirable
	VidageIndesirables = "vidage_indesirables" // courrier indesirable vide (suppression definitive)
	BlocageDeplace     = "blocage_deplace"     // messages d'expediteurs bloques mis au courrier indesirable
	Desinscription     = "desinscription"      // demande de desinscription « en un clic » envoyee
	Lien               = "lien"                // lien de desinscription visite
	Bloque             = "bloque"              // expediteur bloque
	Debloque           = "debloque"            // expediteur debloque
	Signalement        = "signalement"         // message signale a Signal Spam
)

// Modes : qui a declenche l'action.
const (
	Manuel = "manuel" // la personne, a l'ecran
	Auto   = "auto"   // l'application, apres une synchro
	// "" : inconnu (ligne reprise d'un journal d'avant l'historique).
)

// Issues.
const (
	Fait    = "fait"    // tout ce qui etait demande
	Partiel = "partiel" // une partie seulement
	Echec   = "echec"   // rien
)

// Entree : une action.
type Entree struct {
	Date   int64  `json:"date"` // secondes Unix
	Compte string `json:"compte"`
	// Nom : nom du compte au moment de l'action.
	Nom    string `json:"nom,omitempty"`
	Action string `json:"action"`
	Mode   string `json:"mode,omitempty"`
	// Nombre et Taille : messages traites (0 pour une desinscription ou un
	// blocage).
	Nombre int   `json:"nombre,omitempty"`
	Taille int64 `json:"taille,omitempty"`
	// Laisses : messages laisses en place (refuses par le serveur, ou qui ne
	// correspondaient plus a la derniere synchro).
	Laisses int    `json:"laisses,omitempty"`
	Issue   string `json:"issue"`
	// Code : code de l'erreur, quand l'action a echoue ou s'est interrompue.
	Code string `json:"code,omitempty"`
	// Qui : adresse de l'expediteur (desinscription, lien, blocage,
	// signalement).
	Qui string `json:"qui,omitempty"`
}

// Definitive : l'action a supprime des messages pour de bon.
func (e Entree) Definitive() bool {
	return e.Action == VidageCorbeille || e.Action == VidageIndesirables
}

var mu sync.Mutex

// Ajouter ecrit une action a la suite du journal.
func Ajouter(e Entree) error {
	ligne, err := json.Marshal(e)
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	p, err := store.CheminAbsolu(Fichier)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	// Une seule ecriture par ligne : une coupure laisse au pire une ligne
	// incomplete, que Lire ignore. Si le journal finit sur une telle ligne,
	// la nouvelle part a la ligne suivante au lieu de s'y coller.
	if info, err := f.Stat(); err == nil && info.Size() > 0 {
		dernier := make([]byte, 1)
		if _, err := f.ReadAt(dernier, info.Size()-1); err == nil && dernier[0] != '\n' {
			ligne = append([]byte{'\n'}, ligne...)
		}
	}
	_, err = f.Write(append(ligne, '\n'))
	if fermer := f.Close(); err == nil {
		err = fermer
	}
	return err
}

func lire() ([]Entree, error) {
	data, err := store.Load(Fichier)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entree
	for _, ligne := range bytes.Split(data, []byte{'\n'}) {
		if len(bytes.TrimSpace(ligne)) == 0 {
			continue
		}
		var e Entree
		// Une ligne abimee (ecriture interrompue) ne fait pas perdre les
		// autres.
		if json.Unmarshal(ligne, &e) != nil || e.Action == "" || e.Date <= 0 {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// Lire rend toutes les actions, de la plus recente a la plus ancienne (a
// date egale, la derniere ecrite d'abord).
func Lire() ([]Entree, error) {
	mu.Lock()
	out, err := lire()
	mu.Unlock()
	if err != nil {
		return nil, err
	}
	ordre := make([]int, len(out))
	for i := range ordre {
		ordre[i] = i
	}
	sort.SliceStable(ordre, func(i, j int) bool {
		a, b := out[ordre[i]], out[ordre[j]]
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		return ordre[i] > ordre[j]
	})
	tri := make([]Entree, len(out))
	for i, k := range ordre {
		tri[i] = out[k]
	}
	return tri, nil
}

// reecrire : garde les lignes que garder retient, dans leur ordre d'ecriture,
// et rend le nombre de lignes retirees. Le fichier n'est reecrit que si une
// ligne part (ecriture atomique).
func reecrire(garder func(lignes []Entree) []Entree) (int, error) {
	mu.Lock()
	defer mu.Unlock()
	avant, err := lire()
	if err != nil {
		return 0, err
	}
	apres := garder(avant)
	if len(apres) == len(avant) {
		return 0, nil
	}
	var b bytes.Buffer
	for _, e := range apres {
		ligne, err := json.Marshal(e)
		if err != nil {
			return 0, err
		}
		b.Write(ligne)
		b.WriteByte('\n')
	}
	if err := store.Save(Fichier, b.Bytes()); err != nil {
		return 0, err
	}
	return len(avant) - len(apres), nil
}

// Elaguer retire les actions d'avant la date limite (secondes Unix ; 0 : pas
// de limite d'age), puis les plus anciennes au-dela de max lignes (0 : pas de
// borne). Rend le nombre de lignes retirees.
func Elaguer(limite int64, max int) (int, error) {
	return reecrire(func(lignes []Entree) []Entree {
		out := make([]Entree, 0, len(lignes))
		for _, e := range lignes {
			if limite <= 0 || e.Date >= limite {
				out = append(out, e)
			}
		}
		if max > 0 && len(out) > max {
			// Gardees : les max plus recentes ; a date egale, les dernieres
			// ecrites. Par date et non par ordre d'ecriture : des lignes
			// reprises d'un ancien journal sont ecrites apres des lignes
			// plus recentes.
			rangs := make([]int, len(out))
			for k := range rangs {
				rangs[k] = k
			}
			sort.Slice(rangs, func(a, b int) bool {
				if out[rangs[a]].Date != out[rangs[b]].Date {
					return out[rangs[a]].Date > out[rangs[b]].Date
				}
				return rangs[a] > rangs[b]
			})
			gardes := rangs[:max]
			sort.Ints(gardes)
			reste := make([]Entree, max)
			for k, r := range gardes {
				reste[k] = out[r]
			}
			out = reste
		}
		return out
	})
}

// OublierCompte retire les actions du compte (compte supprime) et rend leur
// nombre.
func OublierCompte(compte string) (int, error) {
	return reecrire(func(lignes []Entree) []Entree {
		out := make([]Entree, 0, len(lignes))
		for _, e := range lignes {
			if e.Compte != compte {
				out = append(out, e)
			}
		}
		return out
	})
}
