// Package generique : boites IMAP ordinaires, hors Gmail et Outlook (Orange,
// Free, Infomaniak, ou un serveur saisi a la main). La connexion se fait par
// identifiant et mot de passe, toujours en TLS implicite (paquet imap,
// ConnecterPort) ; la boite se lit dossier par dossier, comme une boite
// Outlook (paquet synchro, LancerDossiers).
package generique

import (
	"errors"
	"regexp"
	"strings"

	"github.com/louis49/purgatorius/internal/imap"
)

// Prereglage : un fournisseur dont le serveur IMAP est connu.
type Prereglage struct {
	Cle  string `json:"cle"`
	Nom  string `json:"nom"`
	Hote string `json:"hote"`
	Port int    `json:"port"`
	// Domaines des adresses de ce fournisseur (sans @), pour le proposer
	// d'apres l'adresse saisie.
	Domaines []string `json:"domaines"`
}

var prereglages = []Prereglage{
	{Cle: "orange", Nom: "Orange", Hote: "imap.orange.fr", Port: imap.PortTLS, Domaines: []string{"orange.fr", "wanadoo.fr"}},
	{Cle: "free", Nom: "Free", Hote: "imap.free.fr", Port: imap.PortTLS, Domaines: []string{"free.fr"}},
	{Cle: "infomaniak", Nom: "Infomaniak", Hote: "mail.infomaniak.com", Port: imap.PortTLS, Domaines: []string{"ik.me", "ikmail.com", "etik.com"}},
}

// Prereglages : les fournisseurs connus, dans l'ordre ou ils sont proposes.
func Prereglages() []Prereglage {
	out := make([]Prereglage, len(prereglages))
	for i, p := range prereglages {
		p.Domaines = append([]string{}, p.Domaines...)
		out[i] = p
	}
	return out
}

// Erreurs de ValiderServeur.
var (
	// ErrServeur : nom de serveur ou port inutilisable.
	ErrServeur = errors.New("serveur IMAP invalide")
	// ErrAutreFournisseur : le serveur est celui de Gmail ou d'Outlook, qui
	// ont leur propre type de compte (la boite Gmail lue dossier par dossier
	// compterait chaque message plusieurs fois ; Outlook refuse les mots de
	// passe).
	ErrAutreFournisseur = errors.New("ce serveur a son propre type de compte")
)

var reHote = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// hotesReserves : serveurs IMAP de Gmail et d'Outlook.
var hotesReserves = map[string]bool{
	"imap.gmail.com": true, "imap.googlemail.com": true,
	"outlook.office365.com": true, "imap-mail.outlook.com": true, "outlook.office.com": true,
}

// ValiderServeur normalise le nom du serveur (minuscules, sans espaces ni
// point final) et le port (993 si 0), et refuse ce qui n'est pas un nom de
// serveur. Aucune connexion n'est ouverte.
func ValiderServeur(hote string, port int) (string, int, error) {
	hote = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(hote)), ".")
	if port == 0 {
		port = imap.PortTLS
	}
	if hote == "" || len(hote) > 253 || !reHote.MatchString(hote) || port < 1 || port > 65535 {
		return "", 0, ErrServeur
	}
	if hotesReserves[hote] {
		return "", 0, ErrAutreFournisseur
	}
	return hote, port, nil
}
