package synchro

// Ecritures dans une boite a dossiers (Outlook.com) : les deux seules actions
// qui la modifient, toutes deux lancees et confirmees a la main.
//
//   - MettreALaCorbeilleDossiers deplace vers la corbeille de la boite (UID
//     MOVE) les messages du Purgatoire des dossiers choisis. Rien n'est
//     supprime : Outlook garde sa corbeille 30 jours.
//   - ViderCorbeilleDossiers supprime definitivement les messages de la
//     corbeille que le cache connait (drapeau \Deleted puis UID EXPUNGE).
//
// Comme pour Gmail (voir corbeille.go), les UID du cache ne sont que des
// candidats. Dans la session, pour chaque dossier : la UIDVALIDITY doit etre
// celle du cache, puis chaque UID est relu (date de reception). Un message
// absent a deja quitte le dossier : il sort du cache et du Purgatoire. Un
// message dont la date ne correspond pas est laisse en place. Tout est
// verifie avant la premiere ecriture ; chaque lot traite sort aussitot du
// cache, si bien qu'une interruption laisse un etat coherent.
//
// Le role des dossiers est relu sur le serveur : rien ne part d'un dossier que
// le serveur donne pour la corbeille ou la boite d'envoi, et rien n'est
// supprime d'un dossier qu'il ne donne pas pour la corbeille.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/microsoft"
)

// CorbeilleSuppression : etape du vidage de la corbeille ou les messages sont
// supprimes ; faits compte les messages supprimes ou refuses.
const CorbeilleSuppression = "suppression"

// aTraiter : les messages d'un dossier a deplacer ou a supprimer.
type aTraiter struct {
	d      cache.Dossier
	cibles []cache.CibleDossier
	surs   []sur // verifies dans la session
}

// sessionDossiers ouvre une session authentifiee et lit les dossiers de la
// boite, avec leur role. Seul point d'entree des ecritures dans une boite a
// dossiers : une boite en lecture seule est refusee ici, avant toute
// connexion. Une boite Gmail aussi, quelles que soient ses options : ces
// ecritures deplacent des messages de dossier en dossier, et une boite Gmail
// n'a que « Tous les messages » dans le cache (sa corbeille passe par
// MettreALaCorbeille).
func sessionDossiers(ctx context.Context, opt OptionsDossiers) (*imap.Client, []imap.Dossier, error) {
	if opt.LectureSeule || opt.Gmail {
		return nil, nil, ErrLectureSeule
	}
	if err := opt.preparer("ecriture"); err != nil {
		return nil, nil, err
	}
	secret, err := opt.secret(ctx)
	if err != nil {
		return nil, nil, err
	}
	cli, err := opt.Connecter(ctx)
	if err != nil {
		return nil, nil, err
	}
	if err := opt.authentifier(cli, secret); err != nil {
		cli.Fermer()
		return nil, nil, err
	}
	liste, err := cli.Dossiers()
	if err != nil {
		cli.Fermer()
		return nil, nil, err
	}
	return cli, liste, nil
}

// ecriture : une mise a la corbeille ou un vidage, de la verification a la
// derniere ecriture.
type ecriture struct {
	ctx      context.Context
	c        *cache.Cache
	cli      *imap.Client
	signaler func(etape string, faits, total int)
	b        BilanCorbeille
	quoi     string // pour le journal
}

func (e *ecriture) echec(err error) (BilanCorbeille, error) {
	if e.ctx.Err() != nil {
		return e.b, e.ctx.Err()
	}
	return e.b, err
}

// ouvrir selectionne le dossier en ecriture et controle sa numerotation.
// refuse : le serveur ne l'ouvre pas (NO), le dossier est laisse tel quel.
func (e *ecriture) ouvrir(d cache.Dossier) (refuse bool, err error) {
	etat, err := e.cli.Selectionner(d.Nom)
	if err != nil {
		if _, ok := refusServeur(err); ok {
			return true, nil
		}
		return false, err
	}
	if d.UIDValidity == 0 || etat.UIDValidity != d.UIDValidity {
		return false, ErrNumerotation
	}
	return false, nil
}

// verifier relit chaque message de chaque dossier et range ceux qui
// correspondent dans surs. Aucune ecriture.
func (e *ecriture) verifier(lots []*aTraiter, total int) error {
	faits, tailles := 0, 0
	var absents []uint64
	for _, l := range lots {
		refuse, err := e.ouvrir(l.d)
		if err != nil {
			return err
		}
		if refuse {
			log.Printf("%s : un dossier refuse par le serveur, %d messages laisses en place", e.quoi, len(l.cibles))
			e.b.Refuses += len(l.cibles)
			faits += len(l.cibles)
			e.signaler(CorbeilleVerification, faits, total)
			continue
		}
		for i := 0; i < len(l.cibles); i += lotCorbeille {
			part := l.cibles[i:min(i+lotCorbeille, len(l.cibles))]
			uids := make([]uint32, len(part))
			for k, x := range part {
				uids[k] = x.UIDIMAP
			}
			lus, err := e.cli.Empreintes(imap.Ensemble(uids))
			if err != nil {
				return err
			}
			for _, x := range part {
				m, present := lus[x.UIDIMAP]
				switch {
				case !present:
					absents = append(absents, x.GmMsgID)
				case m.Date.Unix() != x.Date:
					e.b.Ambigus++
				default:
					if m.Taille != x.Taille {
						tailles++
					}
					l.surs = append(l.surs, sur{x.UIDIMAP, x.Cible})
				}
			}
			faits += len(part)
			e.signaler(CorbeilleVerification, faits, total)
		}
	}
	if len(absents) > 0 {
		if err := e.c.SortirDeLaBoite(absents); err != nil {
			return err
		}
		e.b.Absents += len(absents)
	}
	if tailles > 0 {
		// Exchange peut estimer la taille autrement d'une lecture a l'autre :
		// la date de reception fait foi, l'ecart de taille est seulement note.
		log.Printf("%s : %d messages confirmes par leur date, de taille annoncee differente", e.quoi, tailles)
	}
	if e.b.Ambigus > 0 {
		log.Printf("%s : %d messages qui ne correspondent plus au cache, laisses en place", e.quoi, e.b.Ambigus)
	}
	return nil
}

// agir applique action (un lot d'UID du dossier ouvert) aux messages verifies
// de chaque dossier, lot par lot ; chaque morceau traite sort du cache.
func (e *ecriture) agir(lots []*aTraiter, etape string, action func(d cache.Dossier) func(ensemble string) error) error {
	total := 0
	for _, l := range lots {
		total += len(l.surs)
	}
	e.signaler(etape, 0, total)
	faits := 0
	for _, l := range lots {
		if len(l.surs) == 0 {
			continue
		}
		refuse, err := e.ouvrir(l.d)
		if err != nil {
			return err
		}
		if refuse {
			e.b.Refuses += len(l.surs)
			faits += len(l.surs)
			e.signaler(etape, faits, total)
			continue
		}
		slices.SortFunc(l.surs, func(x, y sur) int { return int(int64(x.uid) - int64(y.uid)) })
		d := &deplacement{ctx: e.ctx, cli: e.cli, action: action(l.d)}
		d.fait = func(morceau []sur) error {
			gms := make([]uint64, len(morceau))
			var taille int64
			for k, x := range morceau {
				gms[k] = x.cible.GmMsgID
				taille += x.cible.Taille
			}
			if err := e.c.SortirDeLaBoite(gms); err != nil {
				// Fait sur le serveur mais encore en cache : la prochaine
				// synchro le constatera.
				return err
			}
			e.b.Deplaces += len(morceau)
			e.b.Taille += taille
			faits += len(morceau)
			e.signaler(etape, faits, total)
			return nil
		}
		for i := 0; i < len(l.surs); i += lotCorbeille {
			if err := e.ctx.Err(); err != nil {
				return err
			}
			part := l.surs[i:min(i+lotCorbeille, len(l.surs))]
			avant := len(d.refuses)
			t := time.Now()
			err := d.lot(part, true)
			nouveaux := len(d.refuses) - avant
			log.Printf("%s : lot de %d messages en %v ; %d faits, %d refuses en tout", e.quoi, len(part), time.Since(t).Round(time.Millisecond), e.b.Deplaces, e.b.Refuses+len(d.refuses))
			if err != nil {
				e.b.Refuses += len(d.refuses)
				return fmt.Errorf("%s : %w", e.quoi, err)
			}
			if len(part) > 1 && nouveaux == len(part) {
				// Rien n'est passe, meme message par message : le refus tient
				// au serveur ou au compte, pas a un message.
				e.b.Refuses += avant
				return fmt.Errorf("%s : %w", e.quoi, d.dernier)
			}
			if nouveaux > 0 {
				faits += nouveaux
				e.signaler(etape, faits, total)
			}
		}
		e.b.Refuses += len(d.refuses)
	}
	if e.b.Refuses > 0 {
		log.Printf("%s : %d messages refuses par le serveur, laisses en place", e.quoi, e.b.Refuses)
	}
	return nil
}

// dossierServeur : un dossier tel que le serveur le decrit a l'instant.
type dossierServeur struct {
	role string // selon le classement du compte (attribut, sinon nom connu)
	// dansCorbeille : le dossier d'attribut \Trash ou l'un de ses
	// sous-dossiers. Plus strict que le role : un dossier seulement nomme
	// comme une corbeille n'en est pas une ici, rien n'y est supprime.
	dansCorbeille bool
	// dansIndesirables : le dossier d'attribut \Junk ou l'un de ses
	// sous-dossiers.
	dansIndesirables bool
}

// destinations : les dossiers du serveur ou les ecritures deplacent des
// messages ("" : le serveur n'en designe pas).
type destinations struct {
	corbeille    string // dossier d'attribut \Trash
	indesirables string // dossier d'attribut \Junk
}

// rolesServeur : les dossiers selon le serveur, et les destinations des
// ecritures (la corbeille, dossier d'attribut \Trash, et le courrier
// indesirable, dossier d'attribut \Junk). classer : le classement du compte,
// le meme qu'a la synchro (les roles du cache et ceux du serveur se comparent
// alors a regle egale). Les destinations ne dependent que des attributs du
// serveur, jamais d'un nom.
func rolesServeur(liste []imap.Dossier, classer func([]imap.Dossier) []microsoft.Dossier) (dossiers map[string]dossierServeur, dest destinations) {
	if classer == nil {
		classer = microsoft.Classer
	}
	special := func(attribut string) (nom, separateur string) {
		for _, d := range liste {
			if d.Special(attribut) {
				return d.Nom, d.Separateur
			}
		}
		return "", ""
	}
	corbeille, sepCorbeille := special(`\Trash`)
	indesirables, sepIndesirables := special(`\Junk`)
	dedans := func(nom, racine, separateur string) bool {
		return racine != "" && (nom == racine || separateur != "" && strings.HasPrefix(nom, racine+separateur))
	}
	dossiers = map[string]dossierServeur{}
	for _, d := range classer(liste) {
		dossiers[d.Nom] = dossierServeur{role: d.Role, dansCorbeille: dedans(d.Nom, corbeille, sepCorbeille), dansIndesirables: dedans(d.Nom, indesirables, sepIndesirables)}
	}
	return dossiers, destinations{corbeille: corbeille, indesirables: indesirables}
}

// lotsDeDossiers : ce que le cache designe dans les dossiers nommes (ceux du
// Purgatoire seulement, ou tous), pour les dossiers que garder retient.
func lotsDeDossiers(c *cache.Cache, noms []string, purgatoire bool, garder func(d cache.Dossier) bool) ([]*aTraiter, error) {
	var lots []*aTraiter
	for _, nom := range noms {
		d, cibles, err := c.CiblesDossier(nom, purgatoire)
		if err != nil {
			return nil, err
		}
		if d.ID == 0 || len(cibles) == 0 || !garder(d) {
			continue
		}
		lots = append(lots, &aTraiter{d: d, cibles: cibles})
	}
	return lots, nil
}

// lotsDeMessages : des messages choisis (numeros du cache), ranges par
// dossier, pour les dossiers que garder retient.
func lotsDeMessages(c *cache.Cache, uids []uint32, garder func(d cache.Dossier) bool) ([]*aTraiter, error) {
	parDossier, err := c.CiblesParUIDs(uids)
	if err != nil {
		return nil, err
	}
	var lots []*aTraiter
	for _, l := range parDossier {
		if len(l.Cibles) > 0 && garder(l.Dossier) {
			lots = append(lots, &aTraiter{d: l.Dossier, cibles: l.Cibles})
		}
	}
	return lots, nil
}

// lancerEcriture : le deroulement commun. lots : ce que le cache designe,
// deja limite aux dossiers que leur role connu permet de traiter. Un dossier
// n'est ensuite traite que si le serveur (garderServeur, d'apres ce qu'il en
// dit a l'instant) le permet aussi. action recoit les destinations que le
// serveur designe et refuse d'agir (erreur) si la sienne manque.
func lancerEcriture(ctx context.Context, c *cache.Cache, opt OptionsDossiers, quoi string, lots []*aTraiter, attendu int,
	rappel func(etape string, faits, total int), capacite, etape string,
	garderServeur func(d dossierServeur) bool,
	action func(cli *imap.Client, dest destinations) (func(d cache.Dossier) func(ensemble string) error, error)) (BilanCorbeille, error) {
	e := &ecriture{ctx: ctx, c: c, quoi: quoi, signaler: func(etape string, faits, total int) {
		if rappel != nil {
			rappel(etape, faits, total)
		}
	}}
	// Ce que le cache designe : exactement ce que l'ecran a montre.
	total := 0
	for _, l := range lots {
		total += len(l.cibles)
	}
	if attendu > 0 && total != attendu {
		return e.b, ErrEcartCorbeille
	}
	if total == 0 {
		return e.b, nil
	}
	debut := time.Now()
	log.Printf("%s : %d messages dans %d dossiers", quoi, total, len(lots))
	e.signaler(CorbeilleVerification, 0, total)

	cli, liste, err := sessionDossiers(ctx, opt)
	if err != nil {
		return e.echec(err)
	}
	defer cli.Fermer()
	e.cli = cli
	if !cli.Capacite(capacite) {
		return e.b, fmt.Errorf("le serveur n'annonce pas %s", capacite)
	}
	roles, dest := rolesServeur(liste, opt.Classer)
	agir, err := action(cli, dest)
	if err != nil {
		return e.b, err
	}
	// Le serveur a le dernier mot sur le role de chaque dossier.
	var retenus []*aTraiter
	var disparus []uint64
	for _, l := range lots {
		vu, present := roles[l.d.Nom]
		switch {
		case !present:
			// Dossier supprime ou renomme depuis la synchro : ses messages
			// ne sont plus la ou le cache les situe.
			for _, x := range l.cibles {
				disparus = append(disparus, x.GmMsgID)
			}
		case !garderServeur(vu):
			log.Printf("%s : un dossier a change de role sur le serveur, %d messages laisses en place", quoi, len(l.cibles))
			e.b.Refuses += len(l.cibles)
		default:
			retenus = append(retenus, l)
		}
	}
	if len(disparus) > 0 {
		if err := c.SortirDeLaBoite(disparus); err != nil {
			return e.b, err
		}
		e.b.Absents += len(disparus)
	}
	total -= len(disparus) + e.b.Refuses

	if err := e.verifier(retenus, total); err != nil {
		return e.echec(err)
	}
	if err := e.agir(retenus, etape, agir); err != nil {
		return e.echec(err)
	}
	log.Printf("%s : %d faits, %d deja partis, %d differents, %d refuses, en %v", quoi, e.b.Deplaces, e.b.Absents, e.b.Ambigus, e.b.Refuses, time.Since(debut).Round(time.Millisecond))
	_ = cli.Deconnecter()
	return e.b, nil
}

// MettreALaCorbeilleDossiers met a la corbeille de la boite les messages du
// Purgatoire qui se trouvent dans les dossiers nommes (ceux que la personne a
// coches). attendu : leur nombre affiche (0 : pas de controle). Les dossiers
// de la corbeille et la boite d'envoi sont ignores, meme nommes. rappel (peut
// etre nil) recoit l'avancement : CorbeilleVerification puis
// CorbeilleDeplacement.
func MettreALaCorbeilleDossiers(ctx context.Context, c *cache.Cache, opt OptionsDossiers, dossiers []string, attendu int, rappel func(etape string, faits, total int)) (BilanCorbeille, error) {
	deplacable := func(role string) bool { return cache.LigneDossier{Role: role}.Deplacable() }
	lots, err := lotsDeDossiers(c, dossiers, true, func(d cache.Dossier) bool { return deplacable(d.Role) })
	if err != nil {
		return BilanCorbeille{}, err
	}
	return lancerEcriture(ctx, c, opt, "corbeille", lots, attendu, rappel, "MOVE", CorbeilleDeplacement,
		func(d dossierServeur) bool { return deplacable(d.role) && !d.dansCorbeille },
		func(cli *imap.Client, dest destinations) (func(cache.Dossier) func(string) error, error) {
			if dest.corbeille == "" {
				return nil, ErrCorbeilleAbsente
			}
			return func(cache.Dossier) func(string) error {
				return func(ensemble string) error { return cli.Deplacer(ensemble, dest.corbeille) }
			}, nil
		})
}

// ErrIndesirablesAbsent : le serveur ne designe aucun dossier comme courrier
// indesirable (attribut \Junk).
var ErrIndesirablesAbsent = errors.New(`dossier "Courrier indesirable" introuvable en IMAP`)

// DeplacableEnIndesirables : un message du dossier de ce role peut partir au
// courrier indesirable. Faux pour ce qui y est deja et pour la boite d'envoi.
func DeplacableEnIndesirables(role string) bool {
	return role != microsoft.RoleIndesirables && role != cache.RoleSortie
}

// MettreEnIndesirablesDossiers deplace vers le courrier indesirable de la
// boite les messages choisis (numeros du cache), apres les memes
// verifications que la mise a la corbeille. attendu : le nombre de messages
// deplacables affiche (0 : pas de controle). Ceux qui sont deja au courrier
// indesirable et ceux de la boite d'envoi sont ignores. Rien n'est supprime.
// rappel (peut etre nil) recoit l'avancement : CorbeilleVerification puis
// CorbeilleDeplacement.
func MettreEnIndesirablesDossiers(ctx context.Context, c *cache.Cache, opt OptionsDossiers, uids []uint32, attendu int, rappel func(etape string, faits, total int)) (BilanCorbeille, error) {
	lots, err := lotsDeMessages(c, uids, func(d cache.Dossier) bool { return DeplacableEnIndesirables(d.Role) })
	if err != nil {
		return BilanCorbeille{}, err
	}
	return lancerEcriture(ctx, c, opt, "indesirables", lots, attendu, rappel, "MOVE", CorbeilleDeplacement,
		func(d dossierServeur) bool { return DeplacableEnIndesirables(d.role) && !d.dansIndesirables },
		func(cli *imap.Client, dest destinations) (func(cache.Dossier) func(string) error, error) {
			if dest.indesirables == "" {
				return nil, ErrIndesirablesAbsent
			}
			return func(cache.Dossier) func(string) error {
				return func(ensemble string) error { return cli.Deplacer(ensemble, dest.indesirables) }
			}, nil
		})
}

// ViderCorbeilleDossiers supprime definitivement de la boite les messages de
// la corbeille (et de ses sous-dossiers) que le cache connait : ceux que
// l'ecran a comptes, pas ceux arrives depuis la derniere synchro. attendu :
// leur nombre affiche (0 : pas de controle). rappel (peut etre nil) recoit
// l'avancement : CorbeilleVerification puis CorbeilleSuppression.
func ViderCorbeilleDossiers(ctx context.Context, c *cache.Cache, opt OptionsDossiers, attendu int, rappel func(etape string, faits, total int)) (BilanCorbeille, error) {
	return viderRole(ctx, c, opt, cache.RoleCorbeille, "vidage de la corbeille", attendu, rappel,
		func(d dossierServeur) bool { return d.dansCorbeille },
		func(dest destinations) error {
			if dest.corbeille == "" {
				return ErrCorbeilleAbsente
			}
			return nil
		})
}

// ViderIndesirablesDossiers supprime definitivement de la boite les messages
// du courrier indesirable (et de ses sous-dossiers) que le cache connait :
// ceux que l'ecran a comptes, pas ceux arrives depuis la derniere synchro.
// Memes verifications et meme avancement que ViderCorbeilleDossiers. Seul le
// dossier que le serveur designe par l'attribut \Junk est concerne : sans
// lui, rien n'est supprime (ErrIndesirablesAbsent).
func ViderIndesirablesDossiers(ctx context.Context, c *cache.Cache, opt OptionsDossiers, attendu int, rappel func(etape string, faits, total int)) (BilanCorbeille, error) {
	return viderRole(ctx, c, opt, cache.RoleIndesirables, "vidage des indesirables", attendu, rappel,
		func(d dossierServeur) bool { return d.dansIndesirables },
		func(dest destinations) error {
			if dest.indesirables == "" {
				return ErrIndesirablesAbsent
			}
			return nil
		})
}

// viderRole : la suppression definitive de tout ce que le cache connait dans
// les dossiers d'un role. dedans : ce que le serveur doit dire du dossier a
// l'instant pour qu'il soit vide ; designe : erreur si le serveur ne designe
// pas le dossier a vider.
func viderRole(ctx context.Context, c *cache.Cache, opt OptionsDossiers, role, quoi string, attendu int, rappel func(etape string, faits, total int),
	dedans func(d dossierServeur) bool, designe func(dest destinations) error) (BilanCorbeille, error) {
	contenu, err := c.ContenuDuRole(role)
	if err != nil {
		return BilanCorbeille{}, err
	}
	noms := make([]string, len(contenu))
	for i, l := range contenu {
		noms[i] = l.Dossier
	}
	lots, err := lotsDeDossiers(c, noms, false, func(d cache.Dossier) bool { return d.Role == role })
	if err != nil {
		return BilanCorbeille{}, err
	}
	return lancerEcriture(ctx, c, opt, quoi, lots, attendu, rappel, "UIDPLUS", CorbeilleSuppression, dedans,
		func(cli *imap.Client, dest destinations) (func(cache.Dossier) func(string) error, error) {
			if err := designe(dest); err != nil {
				return nil, err
			}
			return func(cache.Dossier) func(string) error { return cli.SupprimerDefinitivement }, nil
		})
}
