package synchro

// Lecture de ce que des messages d'une boite rangee par dossiers annoncent
// pour s'en desabonner (en-tetes List-Unsubscribe). Lecture seule : chaque
// dossier est ouvert par EXAMINE, les en-tetes demandes par BODY.PEEK.

import (
	"context"
	"errors"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap"
)

// LireEntetesListe lit les en-tetes de desinscription des messages designes
// par leur numero du cache. Un message qui n'est plus la ou la derniere
// synchro l'a vu (dossier renumerote ou disparu, message parti) ou que le
// serveur refuse de lire est absent du resultat.
func LireEntetesListe(ctx context.Context, c *cache.Cache, opt OptionsDossiers, uids []uint32) (map[uint32]imap.EntetesListe, error) {
	out := map[uint32]imap.EntetesListe{}
	dossiers, err := c.CiblesParUIDs(uids)
	if err != nil {
		return out, err
	}
	if len(dossiers) == 0 {
		return out, nil
	}
	if err := opt.preparer("lecture"); err != nil {
		return out, err
	}
	secret, err := opt.secret(ctx)
	if err != nil {
		return out, err
	}
	cli, err := opt.Connecter(ctx)
	if err != nil {
		return out, err
	}
	defer cli.Fermer()
	echec := func(err error) (map[uint32]imap.EntetesListe, error) {
		if ctx.Err() != nil {
			return map[uint32]imap.EntetesListe{}, ctx.Err()
		}
		return map[uint32]imap.EntetesListe{}, err
	}
	if err := opt.authentifier(cli, secret); err != nil {
		return echec(err)
	}
	for _, l := range dossiers {
		if ctx.Err() != nil {
			return echec(ctx.Err())
		}
		nom, err := nomSurLeServeur(cli, l.Dossier)
		if err != nil {
			return echec(err)
		}
		etat, err := cli.Examiner(nom)
		if err != nil {
			if _, ok := refusServeur(err); ok {
				continue // dossier supprime ou renomme depuis la synchro
			}
			return echec(err)
		}
		if l.Dossier.UIDValidity == 0 || etat.UIDValidity != l.Dossier.UIDValidity {
			continue // ses UID ne designent plus les memes messages
		}
		for _, x := range l.Cibles {
			e, err := cli.EntetesListe(x.UIDIMAP)
			switch {
			case err == nil:
				out[x.UID] = e
			case errors.Is(err, imap.ErrMessageAbsent):
			case LimiteDeDebit(err):
				return echec(err)
			default:
				if _, ok := refusServeur(err); !ok {
					return echec(err)
				}
			}
		}
	}
	return out, nil
}
