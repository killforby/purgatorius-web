package synchro

// Lecture de messages entiers d'une boite rangee par dossiers, pour les
// signaler a un service de lutte contre le courrier frauduleux. Lecture
// seule : chaque dossier est ouvert par EXAMINE, le message demande par
// BODY.PEEK. Chaque message est d'abord verifie comme avant une ecriture
// (numerotation du dossier, date de reception) : ce qui part ailleurs doit
// etre le message que l'ecran a montre, pas un autre qui aurait pris son UID.

import (
	"context"
	"errors"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/microsoft"
)

// Raisons pour lesquelles un message n'a pas ete lu.
const (
	BrutAbsent    = "absent"    // plus la ou la derniere synchro l'a vu
	BrutDifferent = "different" // un autre message porte desormais son numero
	BrutTropGros  = "trop_gros" // au-dela de la taille acceptee
	BrutIllisible = "illisible" // le serveur refuse de le donner
)

// MessageBrut : un message choisi, lu en entier ou non.
type MessageBrut struct {
	UID uint32 // numero du cache
	// Brut : le message tel que la boite le garde ; nil s'il n'a pas ete lu
	// (voir Raison).
	Brut   []byte
	Raison string
	// Indesirable : le message est range au courrier indesirable.
	Indesirable bool
}

// LireBruts lit un a un les messages uids (numeros du cache) et remet chacun
// a pour aussitot, lu ou non : un seul message est en memoire a la fois. max :
// taille acceptee d'un message, en octets. Un numero inconnu du cache est
// remis comme absent. pour arrete la lecture en rendant une erreur, rendue
// telle quelle. Aucune session n'est ouverte si le cache ne connait aucun des
// messages.
func LireBruts(ctx context.Context, c *cache.Cache, opt OptionsDossiers, uids []uint32, max int, pour func(MessageBrut) error) error {
	if max <= 0 {
		return errors.New("lecture de messages sans taille maximale")
	}
	dossiers, err := c.CiblesParUIDs(uids)
	if err != nil {
		return err
	}
	connus := map[uint32]bool{}
	for _, l := range dossiers {
		for _, x := range l.Cibles {
			connus[x.UID] = true
		}
	}
	remis := map[uint32]bool{}
	for _, u := range uids {
		if !connus[u] && !remis[u] {
			remis[u] = true
			if err := pour(MessageBrut{UID: u, Raison: BrutAbsent}); err != nil {
				return err
			}
		}
	}
	if len(connus) == 0 {
		return nil
	}
	if err := opt.preparer("lecture"); err != nil {
		return err
	}
	secret, err := opt.secret(ctx)
	if err != nil {
		return err
	}
	cli, err := opt.Connecter(ctx)
	if err != nil {
		return err
	}
	defer cli.Fermer()
	echec := func(err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	if err := opt.authentifier(cli, secret); err != nil {
		return echec(err)
	}
	// tous remet les messages du dossier qui ne l'ont pas encore ete, avec la
	// meme raison.
	tous := func(l cache.CiblesDuDossier, raison string) error {
		for _, x := range l.Cibles {
			if remis[x.UID] {
				continue
			}
			remis[x.UID] = true
			if err := pour(MessageBrut{UID: x.UID, Raison: raison}); err != nil {
				return err
			}
		}
		return nil
	}
	for _, l := range dossiers {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		nom, err := nomSurLeServeur(cli, l.Dossier)
		if err != nil {
			return echec(err)
		}
		etat, err := cli.Examiner(nom)
		if err != nil {
			if _, ok := refusServeur(err); !ok {
				return echec(err)
			}
			// Dossier supprime ou renomme depuis la synchro.
			if err := tous(l, BrutAbsent); err != nil {
				return err
			}
			continue
		}
		if l.Dossier.UIDValidity == 0 || etat.UIDValidity != l.Dossier.UIDValidity {
			// Ses UID ne designent plus les memes messages.
			if err := tous(l, BrutAbsent); err != nil {
				return err
			}
			continue
		}
		numeros := make([]uint32, len(l.Cibles))
		for i, x := range l.Cibles {
			numeros[i] = x.UIDIMAP
		}
		empreintes, err := cli.Empreintes(imap.Ensemble(numeros))
		if err != nil {
			if _, ok := refusServeur(err); !ok || LimiteDeDebit(err) {
				return echec(err)
			}
			if err := tous(l, BrutIllisible); err != nil {
				return err
			}
			continue
		}
		for _, x := range l.Cibles {
			if remis[x.UID] {
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			m := MessageBrut{UID: x.UID, Indesirable: l.Dossier.Role == microsoft.RoleIndesirables}
			vu, present := empreintes[x.UIDIMAP]
			switch {
			case !present:
				m.Raison = BrutAbsent
			case vu.Date.Unix() != x.Date:
				m.Raison = BrutDifferent
			case vu.Taille > int64(max):
				m.Raison = BrutTropGros
			default:
				brut, err := cli.Brut(x.UIDIMAP, max)
				switch {
				case err == nil:
					m.Brut = brut
				case errors.Is(err, imap.ErrMessageAbsent):
					m.Raison = BrutAbsent
				case errors.Is(err, imap.ErrTropGros):
					m.Raison = BrutTropGros
				case LimiteDeDebit(err):
					return echec(err)
				default:
					if _, ok := refusServeur(err); !ok {
						return echec(err)
					}
					m.Raison = BrutIllisible
				}
			}
			remis[x.UID] = true
			if err := pour(m); err != nil {
				return err
			}
		}
	}
	_ = cli.Deconnecter()
	return nil
}
