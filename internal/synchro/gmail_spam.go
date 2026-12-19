package synchro

import (
	"context"

	"github.com/louis49/purgatorius/internal/cache"
)

// Mise en spam de messages choisis d'une boite Gmail.
//
// Dans Gmail, deplacer un message de « Tous les messages » vers le dossier que
// le serveur designe par \Junk le signale comme spam : il quitte « Tous les
// messages » et tous ses libelles, et Gmail le garde 30 jours dans le spam,
// d'ou il peut etre remis en place. C'est le meme deplacement que la mise a la
// corbeille d'origine (corbeille.go), avec les memes verifications : UIDVALIDITY
// de la boite, chaque message reconnu par son X-GM-MSGID avant le premier
// deplacement, lots rejoues puis coupes sur un refus du serveur. Chaque lot
// parti sort aussitot du cache (et du Purgatoire s'il y etait) : une
// interruption laisse un etat coherent. Rien n'est supprime.

// MettreEnSpamGmail deplace vers le spam de Gmail les messages uids (numeros
// du cache). attendu : leur nombre affiche a la confirmation (0 : pas de
// controle) ; s'il ne correspond pas a ce que le cache designe, rien ne part
// (ErrEcartCorbeille). Les numeros inconnus du cache sont ignores. rappel
// (peut etre nil) recoit l'avancement : CorbeilleVerification puis
// CorbeilleDeplacement. Sans dossier \Junk : ErrIndesirablesAbsent.
func MettreEnSpamGmail(ctx context.Context, c *cache.Cache, opt Options, uids []uint32, attendu int, rappel func(etape string, faits, total int)) (BilanCorbeille, error) {
	// Une boite a dossiers ne passe pas par ici : ses messages ne sont pas
	// dans « Tous les messages » (MettreEnIndesirablesDossiers).
	if _, gmail, err := c.DossierTous(); err != nil {
		return BilanCorbeille{}, err
	} else if !gmail {
		return BilanCorbeille{}, ErrLectureSeule
	}
	parDossier, err := c.CiblesParUIDs(uids)
	if err != nil {
		return BilanCorbeille{}, err
	}
	var cibles []cache.Cible
	for _, l := range parDossier {
		for _, x := range l.Cibles {
			cibles = append(cibles, cache.Cible{UID: x.UID, GmMsgID: x.GmMsgID, Taille: x.Taille})
		}
	}
	return deplacerDeTous(ctx, c, opt, cibles, attendu, versSpam, rappel)
}
