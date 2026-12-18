package generique

import (
	"context"
	"strings"

	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/microsoft"
)

// rolesParNom : noms courants des dossiers speciaux, en minuscules, pour les
// serveurs qui ne les designent pas par un attribut special-use. Un role tire
// de cette table est une supposition (Dossier.Devine) : il sert a presenter la
// boite, jamais a y ecrire sans que la personne l'ait confirme.
var rolesParNom = map[string]string{
	"sent": microsoft.RoleEnvoyes, "sent items": microsoft.RoleEnvoyes, "sent messages": microsoft.RoleEnvoyes, "sent mail": microsoft.RoleEnvoyes, "sent-mail": microsoft.RoleEnvoyes,
	"envoyés": microsoft.RoleEnvoyes, "envoyes": microsoft.RoleEnvoyes, "éléments envoyés": microsoft.RoleEnvoyes, "messages envoyés": microsoft.RoleEnvoyes, "objets envoyés": microsoft.RoleEnvoyes,
	"drafts": microsoft.RoleBrouillons, "draft": microsoft.RoleBrouillons, "brouillons": microsoft.RoleBrouillons, "brouillon": microsoft.RoleBrouillons,
	"archive": microsoft.RoleArchive, "archives": microsoft.RoleArchive,
	"trash": microsoft.RoleCorbeille, "deleted": microsoft.RoleCorbeille, "deleted items": microsoft.RoleCorbeille, "deleted messages": microsoft.RoleCorbeille,
	"corbeille": microsoft.RoleCorbeille, "éléments supprimés": microsoft.RoleCorbeille,
	"junk": microsoft.RoleIndesirables, "spam": microsoft.RoleIndesirables, "junk e-mail": microsoft.RoleIndesirables, "junk email": microsoft.RoleIndesirables, "junk mail": microsoft.RoleIndesirables,
	"bulk mail": microsoft.RoleIndesirables, "indésirables": microsoft.RoleIndesirables, "indesirables": microsoft.RoleIndesirables, "courrier indésirable": microsoft.RoleIndesirables,
	"pourriel": microsoft.RoleIndesirables, "pourriels": microsoft.RoleIndesirables, "quarantaine": microsoft.RoleIndesirables,
	"outbox": microsoft.RoleSortie, "boîte d'envoi": microsoft.RoleSortie,
}

// rolesParHote : noms propres a un fournisseur, qui passent avant la table
// commune. Chez Orange, les messages envoyes sont dans « OUTBOX ».
var rolesParHote = map[string]map[string]string{
	"imap.orange.fr": {"outbox": microsoft.RoleEnvoyes},
}

// Classer rend la regle de classement des dossiers du serveur hote : chaque
// dossier recoit son role et dit s'il entre dans la carte (voir
// microsoft.ClasserAvec). L'attribut special-use donne par le serveur passe
// avant tout ; a defaut, le nom du dossier est compare aux noms courants, au
// premier niveau et juste sous la boite de reception (« INBOX/TRASH » chez
// Orange, « INBOX.Sent » ailleurs). Un role que le serveur designe lui-meme
// n'est jamais devine pour un autre dossier : quand il a sa corbeille, un
// dossier seulement nomme « Trash » reste un dossier ordinaire. Un
// sous-dossier de la corbeille ou des indesirables herite de son parent.
func Classer(hote string) func([]imap.Dossier) []microsoft.Dossier {
	propres := rolesParHote[strings.ToLower(hote)]
	return func(dossiers []imap.Dossier) []microsoft.Dossier {
		designes := map[string]bool{}
		for _, d := range dossiers {
			if r := microsoft.RoleSpecial(d); r != microsoft.RoleAutre {
				designes[r] = true
			}
		}
		return microsoft.ClasserAvec(dossiers, regle(propres, designes))
	}
}

// regle : le role d'un dossier. propres : noms propres au fournisseur ;
// designes : roles que le serveur attribue lui-meme a l'un de ses dossiers.
func regle(propres map[string]string, designes map[string]bool) func(d imap.Dossier, roles map[string]string, devines map[string]bool) (string, bool) {
	return func(d imap.Dossier, roles map[string]string, devines map[string]bool) (string, bool) {
		if r := microsoft.RoleSpecial(d); r != microsoft.RoleAutre {
			return r, false
		}
		if strings.EqualFold(d.Nom, "INBOX") {
			return microsoft.RoleReception, false
		}
		feuille := d.Nom
		if d.Separateur != "" {
			if i := strings.LastIndex(d.Nom, d.Separateur); i > 0 {
				parent := d.Nom[:i]
				if r := roles[parent]; r == microsoft.RoleCorbeille || r == microsoft.RoleIndesirables {
					return r, devines[parent]
				}
				if !strings.EqualFold(parent, "INBOX") {
					return microsoft.RoleAutre, false
				}
				feuille = d.Nom[i+len(d.Separateur):]
			}
		}
		nom := strings.ToLower(feuille)
		r, ok := propres[nom]
		if !ok {
			r = rolesParNom[nom]
		}
		if r == microsoft.RoleAutre || designes[r] {
			return microsoft.RoleAutre, false
		}
		return r, true
	}
}

// EcrituresPossibles : le serveur permet d'ecrire dans la boite sans rien
// supposer. Il designe lui-meme sa corbeille (un dossier selectionnable
// d'attribut \Trash), sait deplacer des messages (MOVE) et supprimer des
// messages precis (UIDPLUS). dossiers et capacites : ceux d'une session
// ouverte (controle de la boite, synchro). Un role devine d'apres un nom ne
// compte jamais.
func EcrituresPossibles(dossiers []microsoft.Dossier, capacites []string) bool {
	deplacer, cibler := false, false
	for _, c := range capacites {
		switch strings.ToUpper(c) {
		case "MOVE":
			deplacer = true
		case "UIDPLUS":
			cibler = true
		}
	}
	if !deplacer || !cibler {
		return false
	}
	for _, d := range dossiers {
		if !d.Compte {
			continue
		}
		for _, a := range d.Attributs {
			if strings.EqualFold(a, `\Trash`) {
				return true
			}
		}
	}
	return false
}

// Options : acces a une boite IMAP generique.
type Options struct {
	// Identifiant de connexion : l'adresse le plus souvent.
	Identifiant string
	MotDePasse  string
	Hote        string
	Port        int // 993 si 0
	// Connecter remplace la connexion TLS a Hote (tests : faux serveur).
	Connecter func(ctx context.Context) (*imap.Client, error)
}

// Tester ouvre la boite avec le mot de passe, liste ses dossiers et compte
// leurs messages, sans rien modifier (ni SELECT ni lecture de message).
func Tester(ctx context.Context, opt Options) (microsoft.Bilan, error) {
	// Un mot de passe ne part jamais vers un serveur non designe.
	if opt.Hote == "" {
		return microsoft.Bilan{}, ErrServeur
	}
	if opt.Connecter == nil {
		opt.Connecter = func(ctx context.Context) (*imap.Client, error) { return imap.ConnecterPort(ctx, opt.Hote, opt.Port) }
	}
	cli, err := opt.Connecter(ctx)
	if err != nil {
		return microsoft.Bilan{}, err
	}
	defer cli.Fermer()
	echec := func(err error) (microsoft.Bilan, error) {
		if ctx.Err() != nil {
			return microsoft.Bilan{}, ctx.Err()
		}
		return microsoft.Bilan{}, err
	}
	if err := cli.AuthentifierMotDePasse(opt.Identifiant, opt.MotDePasse); err != nil {
		return echec(err)
	}
	b, err := microsoft.Inventorier(cli, Classer(opt.Hote))
	if err != nil {
		return echec(err)
	}
	_ = cli.Deconnecter()
	return b, nil
}
