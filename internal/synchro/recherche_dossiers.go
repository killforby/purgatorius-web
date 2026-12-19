package synchro

// Recherche dans le texte des messages d'une boite rangee par dossiers
// (Outlook, Hotmail, Live), ou d'une boite Gmail, dans son dossier unique
// (« Tous les messages »). Le cache ne contient pas le texte : c'est le
// serveur qui cherche (SEARCH BODY), dossier par dossier, et rend les
// messages qui contiennent les mots. Lecture seule : chaque dossier est
// ouvert par EXAMINE, rien n'est telecharge ni ecrit.
//
// Seuls les messages connus du cache sont rendus (un message arrive depuis la
// derniere synchro n'a pas encore de place dans la carte). Un dossier
// renumerote depuis, ou que le serveur refuse d'ouvrir ou de fouiller, est
// saute et compte a part.

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap"
)

// ErrRechercheVide : aucun mot a chercher.
var ErrRechercheVide = errors.New("recherche sans mot")

// ErrRechercheImpossible : les mots ne peuvent pas etre envoyes a ce serveur
// (il ne cherche que de l'ASCII, et un mot n'en est pas meme sans accents).
var ErrRechercheImpossible = errors.New("ces mots ne peuvent pas etre cherches sur ce serveur")

// motsRechercheMax borne le nombre de mots envoyes au serveur.
const motsRechercheMax = 8

// BilanRecherche : resultat d'une recherche dans le texte.
type BilanRecherche struct {
	// UIDs : numeros du cache des messages trouves, tries.
	UIDs []uint32
	// Dossiers interroges ; Ignores : sautes (renumerotes depuis la derniere
	// synchro, ou refuses par le serveur).
	Dossiers, Ignores int
	// SansAccents : le serveur ne cherche que de l'ASCII, les mots lui ont
	// ete envoyes sans leurs accents (Mots).
	SansAccents bool
	// Mots : les mots tels qu'ils ont ete envoyes au serveur.
	Mots []string
}

// motsDe decoupe la recherche en mots, tels que tapes.
func motsDe(recherche string) []string {
	var out []string
	vus := map[string]bool{}
	for _, m := range strings.Fields(recherche) {
		if cle := cache.Plier(m); !vus[cle] {
			vus[cle] = true
			if out = append(out, m); len(out) == motsRechercheMax {
				break
			}
		}
	}
	return out
}

// RechercherTexteDossiers cherche les mots dans le texte des messages de la
// boite. rappel (facultatif) recoit l'avancement : dossier en cours, dossiers
// faits, total.
func RechercherTexteDossiers(ctx context.Context, c *cache.Cache, opt OptionsDossiers, recherche string, rappel func(dossier string, faits, total int)) (BilanRecherche, error) {
	b := BilanRecherche{UIDs: []uint32{}, Mots: motsDe(recherche)}
	if len(b.Mots) == 0 {
		return b, ErrRechercheVide
	}
	if rappel == nil {
		rappel = func(string, int, int) {}
	}
	tous, err := c.Dossiers()
	if err != nil {
		return b, err
	}
	// Dossiers qui ont des messages dans le cache, avec leur correspondance
	// UID IMAP -> numero du cache.
	type aFouiller struct {
		d    cache.Dossier
		uids map[uint32]uint32
	}
	var dossiers []aFouiller
	for _, d := range tous {
		uids, err := c.UIDsParUIDIMAP(d.ID)
		if err != nil {
			return b, err
		}
		if len(uids) > 0 {
			dossiers = append(dossiers, aFouiller{d, uids})
		}
	}
	// Boite Gmail : un seul dossier, ou le numero du cache est l'UID IMAP.
	if d, ok, err := c.DossierTous(); err != nil {
		return b, err
	} else if ok {
		enCache, err := c.UIDs()
		if err != nil {
			return b, err
		}
		if len(enCache) > 0 {
			uids := make(map[uint32]uint32, len(enCache))
			for u := range enCache {
				uids[u] = u
			}
			dossiers = append(dossiers, aFouiller{d, uids})
		}
	}
	if len(dossiers) == 0 {
		return b, nil
	}
	if err := opt.preparer("recherche"); err != nil {
		return b, err
	}
	secret, err := opt.secret(ctx)
	if err != nil {
		return b, err
	}
	cli, err := opt.Connecter(ctx)
	if err != nil {
		return b, err
	}
	// Arret demande : imap.Connecter ferme la connexion, la recherche en
	// cours echoue aussitot.
	defer cli.Fermer()
	echec := func(err error) (BilanRecherche, error) {
		b.UIDs = []uint32{}
		if ctx.Err() != nil {
			return b, ctx.Err()
		}
		return b, err
	}
	if err := opt.authentifier(cli, secret); err != nil {
		return echec(err)
	}
	for i, x := range dossiers {
		if ctx.Err() != nil {
			return echec(ctx.Err())
		}
		nom, err := nomSurLeServeur(cli, x.d)
		if err != nil {
			return echec(err)
		}
		rappel(nom, i, len(dossiers))
		etat, err := cli.Examiner(nom)
		if err != nil {
			if _, ok := refusServeur(err); ok {
				b.Ignores++ // dossier supprime ou renomme depuis la synchro
				continue
			}
			return echec(err)
		}
		if x.d.UIDValidity == 0 || etat.UIDValidity != x.d.UIDValidity {
			b.Ignores++ // ses UID ne designent plus les memes messages
			continue
		}
		trouves, err := cli.RechercherCorps(b.Mots)
		if errors.Is(err, imap.ErrJeuDeCaracteres) && !b.SansAccents {
			// Le serveur ne cherche que de l'ASCII : les mots sans accents.
			plies := make([]string, len(b.Mots))
			for j, m := range b.Mots {
				plies[j] = cache.Plier(m)
			}
			b.Mots, b.SansAccents = plies, true
			trouves, err = cli.RechercherCorps(b.Mots)
		}
		switch {
		case errors.Is(err, imap.ErrJeuDeCaracteres):
			return echec(ErrRechercheImpossible)
		case err != nil:
			if LimiteDeDebit(err) {
				return echec(err)
			}
			if _, ok := refusServeur(err); ok {
				b.Ignores++
				continue
			}
			return echec(err)
		}
		b.Dossiers++
		for _, u := range trouves {
			if uid, ok := x.uids[u]; ok {
				b.UIDs = append(b.UIDs, uid)
			}
		}
	}
	rappel("", len(dossiers), len(dossiers))
	sort.Slice(b.UIDs, func(i, j int) bool { return b.UIDs[i] < b.UIDs[j] })
	return b, nil
}
