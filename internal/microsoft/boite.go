package microsoft

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/louis49/purgatorius/internal/imap"
)

// Roles des dossiers d'une boite Outlook. Outlook n'a pas de « Tous les
// messages » : la boite est la reunion de ses dossiers, corbeille et
// indesirables compris (la carte montre tout ce qui occupe la boite ; le role
// permet de les reperer).
const (
	RoleReception    = "reception"
	RoleEnvoyes      = "envoyes"
	RoleBrouillons   = "brouillons"
	RoleArchive      = "archive"
	RoleCorbeille    = "corbeille"
	RoleIndesirables = "indesirables"
	RoleSortie       = "sortie"
	RoleAutre        = ""
)

// Dossier : un dossier de la boite, tel que le controle l'a vu.
type Dossier struct {
	Nom       string   `json:"nom"`
	Role      string   `json:"role"`
	Attributs []string `json:"attributs"`
	// Messages : nombre de messages ; -1 si le serveur a refuse de le dire.
	Messages int `json:"messages"`
	// Compte : le dossier entre dans la carte, c'est-a-dire qu'il peut
	// contenir des messages (dossier selectionnable).
	Compte bool `json:"compte"`
	// Devine : le role vient du nom du dossier, et non d'un attribut
	// special-use donne par le serveur. Jamais vrai pour la boite de
	// reception, dont le nom (INBOX) est fixe par IMAP.
	Devine bool `json:"devine"`
}

// Bilan d'un controle de la boite.
type Bilan struct {
	// Messages : total des dossiers comptes.
	Messages  int
	Dossiers  []Dossier
	Capacites []string // capacites IMAP de la session (diagnostic)
	Accueil   string   // ligne d'accueil du serveur (diagnostic)
}

// OptionsBoite : acces IMAP a une boite Outlook.
type OptionsBoite struct {
	Adresse string
	// Jeton d'acces OAuth (voir Reglages.Rafraichir).
	Jeton string
	Hote  string // HoteIMAP par defaut
	// Connecter remplace la connexion TLS a Hote (tests : faux serveur).
	Connecter func(ctx context.Context) (*imap.Client, error)
}

// rolesParAttribut : attributs special-use (RFC 6154).
var rolesParAttribut = []struct{ attribut, role string }{
	{`\Trash`, RoleCorbeille},
	{`\Junk`, RoleIndesirables},
	{`\Sent`, RoleEnvoyes},
	{`\Drafts`, RoleBrouillons},
	{`\Archive`, RoleArchive},
}

// rolesParNom : noms connus des dossiers d'Outlook.com, pour les serveurs qui
// n'annoncent pas les attributs special-use. En minuscules.
var rolesParNom = map[string]string{
	"inbox": RoleReception, "boîte de réception": RoleReception,
	"sent": RoleEnvoyes, "sent items": RoleEnvoyes, "éléments envoyés": RoleEnvoyes,
	"drafts": RoleBrouillons, "brouillons": RoleBrouillons,
	"archive": RoleArchive,
	"deleted": RoleCorbeille, "deleted items": RoleCorbeille, "éléments supprimés": RoleCorbeille, "trash": RoleCorbeille,
	"junk": RoleIndesirables, "junk email": RoleIndesirables, "junk e-mail": RoleIndesirables, "courrier indésirable": RoleIndesirables, "spam": RoleIndesirables,
	"outbox": RoleSortie, "boîte d'envoi": RoleSortie,
}

// RoleSpecial : role que le serveur donne lui-meme au dossier par un attribut
// special-use (RFC 6154), ou RoleAutre.
func RoleSpecial(d imap.Dossier) string {
	for _, r := range rolesParAttribut {
		if d.Special(r.attribut) {
			return r.role
		}
	}
	return RoleAutre
}

// roleDe classe un dossier : attribut special-use d'abord, nom connu ensuite
// (premier niveau seulement). Un sous-dossier de la corbeille ou des
// indesirables herite de son parent, les autres sous-dossiers non. devine :
// le role vient du nom (voir Dossier.Devine).
func roleDe(d imap.Dossier, roles map[string]string, devines map[string]bool) (role string, devine bool) {
	if r := RoleSpecial(d); r != RoleAutre {
		return r, false
	}
	if d.Separateur != "" {
		if i := strings.LastIndex(d.Nom, d.Separateur); i > 0 {
			if parent := roles[d.Nom[:i]]; parent == RoleCorbeille || parent == RoleIndesirables {
				return parent, devines[d.Nom[:i]]
			}
			return RoleAutre, false
		}
	}
	role = rolesParNom[strings.ToLower(d.Nom)]
	return role, role != RoleAutre && role != RoleReception
}

// Classer attribue a chaque dossier son role et dit s'il entre dans la carte.
// L'ordre de la liste est conserve.
func Classer(dossiers []imap.Dossier) []Dossier { return ClasserAvec(dossiers, roleDe) }

// ClasserAvec : Classer avec une autre regle de role (boites IMAP
// generiques, paquet generique). role recoit ce qui a deja ete attribue aux
// dossiers de nom plus court (les parents), par nom : leur role, et s'il a
// ete devine.
func ClasserAvec(dossiers []imap.Dossier, role func(d imap.Dossier, roles map[string]string, devines map[string]bool) (string, bool)) []Dossier {
	// Les parents d'abord (noms plus courts), pour l'heritage.
	roles := make(map[string]string, len(dossiers))
	devines := make(map[string]bool, len(dossiers))
	ordre := make([]int, len(dossiers))
	for i := range ordre {
		ordre[i] = i
	}
	sort.SliceStable(ordre, func(a, b int) bool { return len(dossiers[ordre[a]].Nom) < len(dossiers[ordre[b]].Nom) })
	for _, i := range ordre {
		roles[dossiers[i].Nom], devines[dossiers[i].Nom] = role(dossiers[i], roles, devines)
	}
	out := make([]Dossier, len(dossiers))
	for i, d := range dossiers {
		selectionnable := !d.Special(`\Noselect`) && !d.Special(`\NonExistent`)
		out[i] = Dossier{
			Nom: d.Nom, Role: roles[d.Nom], Attributs: append([]string{}, d.Attributs...),
			Compte: selectionnable, Devine: devines[d.Nom],
		}
		if !selectionnable {
			out[i].Messages = -1
		}
	}
	return out
}

// Tester ouvre la boite avec le jeton, liste ses dossiers et compte leurs
// messages, sans rien modifier (ni SELECT ni lecture de message).
func Tester(ctx context.Context, opt OptionsBoite) (Bilan, error) {
	if opt.Hote == "" {
		opt.Hote = HoteIMAP
	}
	if opt.Connecter == nil {
		opt.Connecter = func(ctx context.Context) (*imap.Client, error) { return imap.Connecter(ctx, opt.Hote) }
	}
	cli, err := opt.Connecter(ctx)
	if err != nil {
		return Bilan{}, err
	}
	defer cli.Fermer()
	echec := func(err error) (Bilan, error) {
		if ctx.Err() != nil {
			return Bilan{}, ctx.Err()
		}
		return Bilan{}, err
	}
	if err := cli.AuthentifierOAuth(opt.Adresse, opt.Jeton); err != nil {
		return echec(err)
	}
	b, err := Inventorier(cli, Classer)
	if err != nil {
		return echec(err)
	}
	_ = cli.Deconnecter()
	return b, nil
}

// Inventorier liste les dossiers de la session ouverte (authentifiee), les
// classe avec classer et compte leurs messages, sans rien modifier (ni SELECT
// ni lecture de message).
func Inventorier(cli *imap.Client, classer func([]imap.Dossier) []Dossier) (Bilan, error) {
	liste, err := cli.Dossiers()
	if err != nil {
		return Bilan{}, err
	}
	b := Bilan{Dossiers: classer(liste), Capacites: cli.Capacites(), Accueil: cli.Accueil}
	for i := range b.Dossiers {
		d := &b.Dossiers[i]
		if d.Messages < 0 { // non selectionnable
			continue
		}
		n, err := cli.NombreMessages(d.Nom)
		if err != nil {
			// Un dossier que le serveur refuse de compter (NO, BAD) n'empeche
			// pas le controle : il est signale par -1. Une connexion perdue,
			// si.
			var es *imap.ErreurServeur
			if !errors.As(err, &es) {
				return Bilan{}, err
			}
			n = -1
		}
		d.Messages = n
		if d.Compte && n > 0 {
			b.Messages += n
		}
	}
	return b, nil
}
