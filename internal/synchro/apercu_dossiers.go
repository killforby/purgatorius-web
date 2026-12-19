package synchro

// Apercu d'un message d'une boite rangee par dossiers (Outlook, Hotmail,
// Live, autre messagerie IMAP) ou d'une boite Gmail (OptionsDossiers.Gmail) :
// son texte et la liste de ses pieces jointes, lus a la demande.
// Lecture seule : le dossier est ouvert par EXAMINE, le contenu demande par
// BODY.PEEK (le message n'est pas marque comme lu), rien n'est ecrit dans le
// cache et aucune piece jointe n'est telechargee.

import (
	"context"
	"errors"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap"
)

// ErrApercuAbsent : le message n'est plus la ou la derniere synchro l'a vu
// (deplace, supprime, ou inconnu du cache). Une synchro remet la carte a jour.
var ErrApercuAbsent = errors.New("message absent de son dossier")

// ApercuDossiers lit l'apercu du message uid (identifiant du cache). Erreurs
// propres : ErrApercuAbsent, ErrNumerotation (dossier renumerote depuis la
// derniere synchro : ses UID ne designent plus les memes messages).
func ApercuDossiers(ctx context.Context, c *cache.Cache, opt OptionsDossiers, uid uint32) (imap.Apercu, error) {
	e, connu, err := c.EmplacementMessage(uid)
	if err != nil {
		return imap.Apercu{}, err
	}
	if !connu {
		return imap.Apercu{}, ErrApercuAbsent
	}
	if err := opt.preparer("apercu"); err != nil {
		return imap.Apercu{}, err
	}
	secret, err := opt.secret(ctx)
	if err != nil {
		return imap.Apercu{}, err
	}
	cli, err := opt.Connecter(ctx)
	if err != nil {
		return imap.Apercu{}, err
	}
	// Annulation (un autre message est demande, l'application s'arrete) :
	// imap.Connecter ferme la connexion, la lecture en cours echoue aussitot.
	defer cli.Fermer()
	echec := func(err error) (imap.Apercu, error) {
		if ctx.Err() != nil {
			return imap.Apercu{}, ctx.Err()
		}
		return imap.Apercu{}, err
	}
	if err := opt.authentifier(cli, secret); err != nil {
		return echec(err)
	}
	nom := e.Dossier
	if e.Tous {
		if nom, err = nomSurLeServeur(cli, cache.Dossier{Role: cache.RoleTous}); err != nil {
			return echec(err)
		}
	}
	etat, err := cli.Examiner(nom)
	if err != nil {
		if _, ok := refusServeur(err); ok {
			return echec(ErrApercuAbsent) // dossier supprime ou renomme
		}
		return echec(err)
	}
	if e.UIDValidity == 0 || etat.UIDValidity != e.UIDValidity {
		return echec(ErrNumerotation)
	}
	a, err := cli.Apercu(e.UIDIMAP)
	if errors.Is(err, imap.ErrMessageAbsent) {
		return echec(ErrApercuAbsent)
	}
	if err != nil {
		return echec(err)
	}
	return a, nil
}
