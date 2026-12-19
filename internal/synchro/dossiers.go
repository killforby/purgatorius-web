package synchro

// Synchro d'une boite a dossiers (Outlook.com, Hotmail, Live), en lecture
// seule. Gmail expose toute la boite dans « Tous les messages » ; ici la boite
// est la reunion de ses dossiers, lus l'un apres l'autre en IMAP standard
// (EXAMINE, UID SEARCH, UID FETCH), sans extension de Gmail.
//
// Comme Lancer, une synchro interrompue reprend ou elle s'est arretee : seuls
// les messages absents du cache sont lus, du plus recent au plus ancien dans
// chaque dossier. Le serveur n'a pas CONDSTORE : l'etat lu / non lu des
// messages deja en cache est relu en entier a chaque synchro (drapeaux seuls).
//
// Un message que le serveur ne sait pas rendre ne bloque pas la synchro : il
// est ecarte (et retente a la synchro suivante), que le serveur le refuse
// (NO) ou qu'il coupe la connexion en le lisant.
//
// Un message deplace d'un dossier a un autre est, pour IMAP, supprime de l'un
// et cree dans l'autre : il est relu, et sort du Purgatoire s'il y etait.

import (
	"context"
	"errors"
	"log"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/microsoft"
)

// ErrAucunDossier : le serveur n'a liste aucun dossier lisible. Le cache n'est
// pas touche (une liste vide ne veut pas dire une boite vide).
var ErrAucunDossier = errors.New("aucun dossier lisible dans la boite")

// marqueDossiers : valeur de la cle meta « uidvalidity » d'une boite a
// dossiers. Chaque dossier a sa propre UIDVALIDITY (table dossiers) ; la cle
// ne sert ici qu'a dire que le cache a deja ete synchronise.
const marqueDossiers = "dossiers"

// OptionsDossiers : synchro d'une boite a dossiers. La session s'ouvre soit
// par jeton OAuth (Jeton : boite Outlook), soit par mot de passe (MotDePasse :
// boite IMAP generique), jamais les deux.
type OptionsDossiers struct {
	Adresse string
	// Jeton rend un jeton d'acces OAuth valide. Appele a chaque connexion : la
	// duree de vie d'un jeton (une heure environ) est plus courte que la
	// premiere synchro d'une grosse boite.
	Jeton func(ctx context.Context) (string, error)
	// MotDePasse rend le mot de passe d'une boite IMAP generique (paquet
	// generique), appele a chaque connexion. La session s'ouvre alors avec
	// Identifiant (Adresse si vide) sur Hote, qui doit etre donne : un mot de
	// passe ne part jamais vers un serveur par defaut.
	MotDePasse  func(ctx context.Context) (string, error)
	Identifiant string
	Hote        string // microsoft.HoteIMAP par defaut (boite Outlook seulement)
	Port        int    // 993 si 0
	Lot         int    // messages par FETCH (200 par defaut)
	// Connecter remplace la connexion TLS a Hote (tests : faux serveur).
	Connecter func(ctx context.Context) (*imap.Client, error)
	// Essais : connexions perdues de suite, sans aucun message lu entre deux,
	// avant d'abandonner (3 par defaut).
	Essais int
	// Classer attribue leur role aux dossiers (microsoft.Classer par defaut ;
	// generique.Classer pour une boite IMAP generique).
	Classer func([]imap.Dossier) []microsoft.Dossier
	// Inventaire (peut etre nil) recoit, a chaque passe de synchro, les
	// dossiers classes et les capacites du serveur : ce que la session vient
	// de constater, sans rien lire de plus.
	Inventaire func(dossiers []microsoft.Dossier, capacites []string)
	// Gmail : boite Gmail, pour les lectures a la demande (apercu, recherche
	// dans le texte, en-tetes de desinscription, message entier). La session
	// s'ouvre par le mot de passe d'application (MotDePasse), sur le serveur
	// de Gmail si Hote est vide, et tout se lit dans « Tous les messages »,
	// que le serveur designe par \All. La synchro d'une boite Gmail reste
	// celle de Lancer.
	Gmail bool
	// MotDePasseGmail : boite a dossiers sur le serveur de Gmail (le spam et
	// la corbeille d'un compte Gmail, qui ne sont pas dans « Tous les
	// messages »). Les dossiers se lisent chacun sous son nom, comme ceux
	// d'une boite IMAP generique ; seule la session s'ouvre comme celle de la
	// synchro de Gmail : LOGIN, avec l'adresse et le mot de passe
	// d'application sans ses espaces.
	MotDePasseGmail bool
	// LectureSeule : rien ne doit etre ecrit dans la boite avec ces options.
	// Toute ecriture (corbeille, indesirables, vidages) est refusee avant
	// meme d'ouvrir une connexion (ErrLectureSeule).
	LectureSeule bool
}

// nomSurLeServeur rend le nom IMAP du dossier d : le sien, ou, pour le dossier
// unique d'une boite Gmail (cache.RoleTous), celui que le serveur designe par
// \All (ErrTousLesMessagesAbsent s'il ne l'expose pas en IMAP).
func nomSurLeServeur(cli *imap.Client, d cache.Dossier) (string, error) {
	if d.Role != cache.RoleTous {
		return d.Nom, nil
	}
	dossiers, err := cli.Dossiers()
	if err != nil {
		return "", err
	}
	for _, x := range dossiers {
		if x.Special(`\All`) {
			return x.Nom, nil
		}
	}
	return "", ErrTousLesMessagesAbsent
}

// ErrLectureSeule : ecriture demandee sur une boite ouverte en lecture seule.
var ErrLectureSeule = errors.New("boite en lecture seule")

// ErrSansServeur : boite a mot de passe sans serveur designe.
var ErrSansServeur = errors.New("boite a mot de passe sans serveur")

// preparer complete les options (serveur, connexion, classement des dossiers)
// et refuse celles qui ne disent pas comment ouvrir la session. quoi nomme
// l'operation dans l'erreur.
func (opt *OptionsDossiers) preparer(quoi string) error {
	if opt.Gmail {
		if opt.Jeton != nil || opt.MotDePasse == nil {
			return errors.New(quoi + " : une boite Gmail s'ouvre par son mot de passe d'application")
		}
		if opt.Hote == "" {
			opt.Hote = imap.HoteGmail
		}
	}
	switch {
	case opt.Jeton == nil && opt.MotDePasse == nil:
		return errors.New(quoi + " sans jeton d'acces")
	case opt.Jeton != nil && opt.MotDePasse != nil:
		return errors.New(quoi + " : jeton et mot de passe a la fois")
	case opt.MotDePasse != nil && opt.Hote == "":
		return ErrSansServeur
	}
	if opt.Hote == "" {
		opt.Hote = microsoft.HoteIMAP
	}
	if opt.Connecter == nil {
		hote, port := opt.Hote, opt.Port
		opt.Connecter = func(ctx context.Context) (*imap.Client, error) { return imap.ConnecterPort(ctx, hote, port) }
	}
	if opt.Classer == nil {
		opt.Classer = microsoft.Classer
	}
	return nil
}

// secret rend ce qui ouvrira la session : jeton d'acces ou mot de passe.
func (opt OptionsDossiers) secret(ctx context.Context) (string, error) {
	if opt.MotDePasse != nil {
		return opt.MotDePasse(ctx)
	}
	return opt.Jeton(ctx)
}

// authentifier ouvre la session de cli avec le secret rendu par secret.
func (opt OptionsDossiers) authentifier(cli *imap.Client, secret string) error {
	if opt.MotDePasse == nil {
		return cli.AuthentifierOAuth(opt.Adresse, secret)
	}
	if opt.Gmail || opt.MotDePasseGmail {
		// Comme la synchro de Gmail : l'adresse, et le mot de passe
		// d'application sans ses espaces.
		return cli.Authentifier(opt.Adresse, secret)
	}
	identifiant := opt.Identifiant
	if identifiant == "" {
		identifiant = opt.Adresse
	}
	return cli.AuthentifierMotDePasse(identifiant, secret)
}

// liaisonPerdue : la session IMAP ne repond plus (connexion coupee, jeton
// expire, session fermee par le serveur). La synchro se reconnecte et reprend.
type liaisonPerdue struct {
	err error
	// coupure : la connexion elle-meme est tombee (ou la reponse du serveur
	// est illisible), par opposition a une session qui refuse tout.
	coupure bool
	// dossier, lot : lecture de messages en cours quand la connexion est
	// tombee (lot vide : elle est tombee ailleurs).
	dossier string
	lot     []uint32
}

func (e *liaisonPerdue) Error() string { return e.err.Error() }
func (e *liaisonPerdue) Unwrap() error { return e.err }

// perdue classe une erreur du client IMAP : un refus du serveur (NO, BAD)
// concerne la commande, tout le reste la connexion.
func perdue(err error) error {
	var es *imap.ErreurServeur
	if err == nil || errors.As(err, &es) {
		return err
	}
	return &liaisonPerdue{err: err, coupure: true}
}

// reprise : ce que la synchro retient d'une session a la suivante quand la
// connexion tombe pendant la lecture d'un lot, deux fois de suite sans rien
// lire entre les deux. Les messages du lot deviennent suspects : ils sont lus
// un par un. Celui qui fait encore tomber la connexion, lu seul, est ecarte
// jusqu'a la synchro suivante.
type reprise struct {
	suspects map[string]map[uint32]bool // dossier -> UID a lire un par un
	ecartes  map[string]map[uint32]bool // dossier -> UID ecartes
	nombre   int                        // messages ecartes
	deSuite  int                        // ecartes de suite, sans aucun message lu entre deux
}

func noter(m map[string]map[uint32]bool, dossier string, uids []uint32) {
	if m[dossier] == nil {
		m[dossier] = map[uint32]bool{}
	}
	for _, u := range uids {
		m[dossier][u] = true
	}
}

// Bornes des messages ecartes pour coupure : au-dela, ce n'est plus l'affaire
// de quelques messages, la synchro s'arrete sur l'erreur.
const (
	ecartesMax        = 25 // par synchro
	ecartesDeSuiteMax = 2  // sans aucun message lu entre deux
)

// lots decoupe les UID a lire en lots de taille au plus n, dans l'ordre. Un
// UID suspect forme un lot a lui seul.
func lots(aLire []uint32, n int, suspects map[uint32]bool) [][]uint32 {
	var out [][]uint32
	var courant []uint32
	clore := func() {
		if len(courant) > 0 {
			out = append(out, courant)
			courant = nil
		}
	}
	for _, u := range aLire {
		if suspects[u] {
			clore()
			out = append(out, []uint32{u})
			continue
		}
		if courant = append(courant, u); len(courant) == n {
			clore()
		}
	}
	clore()
	return out
}

// refus : err est-il un refus du serveur (NO, BAD) ?
func refus(err error) (*imap.ErreurServeur, bool) {
	var es *imap.ErreurServeur
	ok := errors.As(err, &es)
	return es, ok
}

// pause attend d, ou l'annulation de ctx (remplacee dans les tests).
var pause = func(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

var reAttenteServeur = regexp.MustCompile(`(?i)backoff time:\s*(\d+)\s*milliseconds`)

// Bornes de l'attente demandee par un serveur qui limite le debit.
const (
	attenteDefaut = 30 * time.Second
	attenteMax    = 5 * time.Minute
	attentesMax   = 3 // par lot
)

// ralenti dit si le refus est une limitation de debit d'Exchange (« Request is
// throttled. Suggested Backoff Time: 25000 milliseconds ») et combien de temps
// attendre avant de reessayer.
func ralenti(es *imap.ErreurServeur) (time.Duration, bool) {
	t := strings.ToLower(es.Texte)
	if !strings.Contains(t, "throttl") && !strings.Contains(t, "backoff") {
		return 0, false
	}
	d := attenteDefaut
	if m := reAttenteServeur.FindStringSubmatch(es.Texte); m != nil {
		if ms, err := strconv.ParseInt(m[1], 10, 64); err == nil && ms > 0 {
			d = time.Duration(ms)*time.Millisecond + time.Second
		}
	}
	return min(d, attenteMax), true
}

// rangDossier : ordre de lecture. La boite de reception d'abord (la carte se
// remplit par l'essentiel), les indesirables et la corbeille en dernier.
func rangDossier(role string) int {
	switch role {
	case microsoft.RoleReception:
		return 0
	case microsoft.RoleIndesirables:
		return 2
	case microsoft.RoleCorbeille:
		return 3
	}
	return 1
}

// nomJournal : nom d'un dossier pour le journal. Seuls les dossiers reconnus
// (reception, corbeille...) sont nommes ; ceux que la personne a crees restent
// anonymes.
func nomJournal(d microsoft.Dossier) string {
	if d.Role == microsoft.RoleAutre {
		return "(sans role)"
	}
	return d.Role
}

// duLotDossier ne garde que les messages demandes dans le lot, une fois
// chacun (voir DuLot ; ici les messages n'ont pas de X-GM-MSGID).
func duLotDossier(lot []uint32, msgs []imap.Message) []imap.Message {
	attendus := make(map[uint32]bool, len(lot))
	for _, u := range lot {
		attendus[u] = true
	}
	out := msgs[:0]
	for _, m := range msgs {
		if attendus[m.UID] {
			attendus[m.UID] = false
			out = append(out, m)
		}
	}
	return out
}

// LancerDossiers synchronise le cache avec une boite a dossiers. rappel peut
// etre nil. Une connexion perdue en cours de route est rouverte (avec un
// nouveau jeton) et la lecture reprend la ou elle en etait.
func LancerDossiers(ctx context.Context, c *cache.Cache, opt OptionsDossiers, rappel func(Progression)) (Bilan, error) {
	if opt.Gmail {
		// Une boite Gmail lue dossier par dossier compterait chaque message
		// autant de fois qu'il a de libelles : sa synchro est celle de Lancer.
		return Bilan{}, errors.New("synchro : une boite Gmail ne se synchronise pas dossier par dossier")
	}
	debut := time.Now()
	if opt.Lot <= 0 {
		opt.Lot = 200
	}
	if opt.Essais <= 0 {
		opt.Essais = 3
	}
	if err := opt.preparer("synchro"); err != nil {
		return Bilan{}, err
	}
	signaler := func(p Progression) {
		if rappel != nil {
			rappel(p)
		}
	}
	var bilan Bilan
	var derniere Progression
	rep := &reprise{suspects: map[string]map[uint32]bool{}, ecartes: map[string]map[uint32]bool{}}
	echecs := 0 // sessions perdues de suite sans aucun message lu
	for {
		b, p, err := passeDossiers(ctx, c, opt, rep, signaler)
		bilan.Lus += b.Lus
		bilan.Supprimes += b.Supprimes
		bilan.Actualises += b.Actualises
		bilan.Octets += b.Octets
		bilan.Total = b.Total
		if err == nil {
			derniere = p
			break
		}
		if ctx.Err() != nil {
			return Bilan{}, ctx.Err()
		}
		var lp *liaisonPerdue
		if !errors.As(err, &lp) {
			return Bilan{}, err
		}
		if b.Lus > 0 {
			echecs, rep.deSuite = 0, 0
		}
		echecs++
		switch {
		case echecs >= 2 && len(lp.lot) > 1:
			// La connexion tombe de nouveau sur le meme lot : ses messages
			// seront lus un par un.
			noter(rep.suspects, lp.dossier, lp.lot)
			log.Printf("synchro : connexion perdue deux fois sur un lot de %d messages, lecture un par un", len(lp.lot))
		case echecs >= 2 && len(lp.lot) == 1:
			// Lu seul, le message fait encore tomber la connexion.
			if rep.nombre >= ecartesMax || rep.deSuite >= ecartesDeSuiteMax {
				return Bilan{}, err
			}
			noter(rep.ecartes, lp.dossier, lp.lot)
			rep.nombre++
			rep.deSuite++
			echecs = 0
			log.Printf("synchro : un message fait tomber la connexion, ecarte jusqu'a la prochaine synchro")
		case echecs >= opt.Essais:
			return Bilan{}, err
		default:
			log.Printf("synchro : session IMAP perdue apres %d messages lus (%s), reprise", b.Lus, CodeErreur(err))
		}
		if err := pause(ctx, time.Duration(max(echecs, 1))*2*time.Second); err != nil {
			return Bilan{}, err
		}
	}
	bilan.Duree = time.Since(debut)
	signaler(Progression{Etape: EtapeTerminee, Faits: derniere.Faits, Total: derniere.Total, Volume: derniere.Volume, Octets: derniere.Octets, Debit: derniere.Debit})
	return bilan, nil
}

// planDossier : ce qu'il reste a lire dans un dossier.
type planDossier struct {
	d     cache.Dossier
	vu    microsoft.Dossier
	aLire []uint32 // UID IMAP, du plus recent au plus ancien
}

// passeDossiers : une session IMAP, de la connexion a la fin de la lecture.
// En cas d'erreur, le bilan et la progression disent ce qui a ete fait avant.
func passeDossiers(ctx context.Context, c *cache.Cache, opt OptionsDossiers, rep *reprise, signaler func(Progression)) (b Bilan, p Progression, err error) {
	signaler(Progression{Etape: EtapeConnexion})
	secret, err := opt.secret(ctx)
	if err != nil {
		return b, p, err
	}
	cli, err := opt.Connecter(ctx)
	if err != nil {
		return b, p, err
	}
	defer cli.Fermer()
	defer func() { b.Octets = cli.Octets() }()
	if err := opt.authentifier(cli, secret); err != nil {
		return b, p, err
	}
	liste, err := cli.Dossiers()
	if err != nil {
		return b, p, perdue(err)
	}
	var dossiers []microsoft.Dossier
	var noms []string
	classes := opt.Classer(liste)
	if opt.Inventaire != nil {
		opt.Inventaire(classes, cli.Capacites())
	}
	for _, d := range classes {
		if d.Compte {
			dossiers = append(dossiers, d)
			noms = append(noms, d.Nom)
		}
	}
	if len(dossiers) == 0 {
		return b, p, ErrAucunDossier
	}
	sort.SliceStable(dossiers, func(i, j int) bool { return rangDossier(dossiers[i].Role) < rangDossier(dossiers[j].Role) })
	if err := c.EcrireMeta("uidvalidity", marqueDossiers); err != nil {
		return b, p, err
	}

	// Inventaire : ce que chaque dossier contient, compare au cache.
	signaler(Progression{Etape: EtapeListe})
	complet := true // faux des qu'un dossier ou un message n'a pas pu etre lu
	var plans []planDossier
	dejaEnCache := 0
	for _, vu := range dossiers {
		etat, err := cli.Examiner(vu.Nom)
		if err != nil {
			if _, ok := refus(err); !ok {
				return b, p, perdue(err)
			}
			// Dossier que le serveur refuse d'ouvrir : ce que le cache en
			// connait est garde tel quel.
			log.Printf("synchro : dossier %s refuse par le serveur, ignore", nomJournal(vu))
			complet = false
			continue
		}
		d, vide, err := c.OuvrirDossier(vu.Nom, vu.Role, etat.UIDValidity)
		if err != nil {
			return b, p, err
		}
		serveur, err := cli.RechercherUID("ALL")
		if err != nil {
			if _, ok := refus(err); !ok {
				return b, p, perdue(err)
			}
			log.Printf("synchro : contenu du dossier %s refuse par le serveur, ignore", nomJournal(vu))
			complet = false
			continue
		}
		b.Total += len(serveur)
		enCache, err := c.UIDsDossier(d.ID)
		if err != nil {
			return b, p, err
		}
		aLire, aSupprimer := Planifier(serveur, enCache)
		if err := c.SupprimerDuDossier(d.ID, aSupprimer); err != nil {
			return b, p, err
		}
		if ecartes := rep.ecartes[vu.Nom]; len(ecartes) > 0 {
			aLire = slices.DeleteFunc(aLire, func(u uint32) bool { return ecartes[u] })
			complet = false
		}
		b.Supprimes += len(aSupprimer)
		restent := len(enCache) - len(aSupprimer)
		dejaEnCache += restent
		if restent > 0 && !vide {
			lus := make(map[uint32]bool, restent)
			err := cli.Drapeaux(func(uid uint32, lu bool) { lus[uid] = lu })
			if _, ok := refus(err); err != nil && !ok {
				return b, p, perdue(err)
			} else if err != nil {
				log.Printf("synchro : etat lu / non lu du dossier %s refuse par le serveur", nomJournal(vu))
			} else {
				n, err := c.ActualiserLus(d.ID, lus)
				if err != nil {
					return b, p, err
				}
				b.Actualises += n
			}
		}
		if len(aLire) > 0 {
			plans = append(plans, planDossier{d: d, vu: vu, aLire: aLire})
		}
	}
	// Dossiers supprimes ou renommes cote serveur.
	retires, err := c.GarderDossiers(noms)
	if err != nil {
		return b, p, err
	}
	b.Supprimes += retires

	// Lecture des messages absents du cache.
	p = Progression{Etape: EtapeEntetes, DejaEnCache: dejaEnCache}
	for _, pl := range plans {
		p.Total += len(pl.aLire)
	}
	signaler(p)
	debutLecture := time.Now()
	octets0 := cli.Octets()
	lecteur := &lecteurDossier{ctx: ctx, cli: cli}
	for _, pl := range plans {
		etat, err := cli.Examiner(pl.d.Nom)
		if _, ok := refus(err); err != nil && !ok {
			return b, p, perdue(err)
		}
		// Dossier refuse, ou renumerote entre l'inventaire et la lecture : la
		// synchro suivante le reprendra.
		if err != nil || etat.UIDValidity != pl.d.UIDValidity {
			log.Printf("synchro : dossier %s non lu (refuse ou renumerote pendant la synchro)", nomJournal(pl.vu))
			complet = false
			p.Faits += len(pl.aLire)
			signaler(p)
			continue
		}
		lecteur.nom = pl.d.Nom
		for _, lot := range lots(pl.aLire, opt.Lot, rep.suspects[pl.d.Nom]) {
			slices.Sort(lot)
			msgs, err := lecteur.lire(lot)
			if err != nil {
				var lp *liaisonPerdue
				if errors.As(err, &lp) && lp.coupure {
					lp.dossier, lp.lot = pl.d.Nom, lot
				}
				return b, p, err
			}
			if err := c.EnregistrerDossier(pl.d, msgs); err != nil {
				return b, p, err
			}
			if len(msgs) < len(lot) {
				complet = false
			}
			for _, m := range msgs {
				p.Volume += m.Taille
				if a := m.Date.Year(); m.Date.Unix() > 0 && (p.AnneeLaPlusVieille == 0 || a < p.AnneeLaPlusVieille) {
					p.AnneeLaPlusVieille = a
				}
			}
			b.Lus += len(msgs)
			p.Faits += len(lot)
			p.Octets = cli.Octets() - octets0
			if ecoule := time.Since(debutLecture).Seconds(); ecoule > 0 {
				p.Debit = float64(p.Faits) / ecoule
				p.Restant = time.Duration(float64(p.Total-p.Faits) / p.Debit * float64(time.Second))
			}
			signaler(p)
		}
	}
	if lecteur.illisibles > 0 {
		log.Printf("synchro : %d messages que le serveur refuse de lire, absents de la carte", lecteur.illisibles)
	}

	// Comme pour Gmail, le Purgatoire n'est nettoye que si le cache reflete
	// toute la boite : apres une recreation du cache, les messages pas encore
	// relus passeraient pour disparus.
	if !complet {
		log.Printf("synchro : boite lue en partie, Purgatoire non nettoye")
	} else if _, err := c.NettoyerPurgatoire(); err != nil {
		return b, p, err
	}
	if err := c.EcrireMeta("derniere_synchro", time.Now().UTC().Format(time.RFC3339)); err != nil {
		return b, p, err
	}
	_ = cli.Deconnecter()
	return b, p, nil
}

// lecteurDossier lit les messages du dossier ouvert, lot par lot.
type lecteurDossier struct {
	ctx        context.Context
	cli        *imap.Client
	nom        string // dossier ouvert
	illisibles int    // messages refuses un par un par le serveur
}

// recuperer : un FETCH, reessaye apres l'attente demandee si le serveur limite
// le debit.
func (l *lecteurDossier) recuperer(lot []uint32, sansStructure bool) ([]imap.Message, error) {
	for essai := 0; ; essai++ {
		msgs := make([]imap.Message, 0, len(lot))
		err := l.cli.RecupererStandard(imap.Ensemble(lot), sansStructure, func(m imap.Message) { msgs = append(msgs, m) })
		if err == nil {
			return duLotDossier(lot, msgs), nil
		}
		es, ok := refus(err)
		if !ok {
			return nil, perdue(err)
		}
		attente, limite := ralenti(es)
		if !limite || essai >= attentesMax {
			return nil, err
		}
		log.Printf("synchro : le serveur limite le debit, attente de %v", attente.Round(time.Second))
		if err := pause(l.ctx, attente); err != nil {
			return nil, err
		}
	}
}

// lire lit un lot. Si le serveur le refuse, la session est d'abord verifiee
// (un refus general n'est pas l'affaire d'un message), puis le lot est coupe
// en deux jusqu'a isoler le ou les messages en cause.
func (l *lecteurDossier) lire(lot []uint32) ([]imap.Message, error) {
	msgs, err := l.recuperer(lot, false)
	if err == nil {
		return msgs, nil
	}
	es, ok := refus(err)
	if !ok {
		return nil, err
	}
	if _, limite := ralenti(es); limite {
		return nil, err
	}
	if _, err := l.cli.Examiner(l.nom); err != nil {
		if _, ok := refus(err); ok {
			// Le serveur refuse tout, meme de rouvrir le dossier : session a
			// refaire (jeton expire, session perdue cote serveur).
			return nil, &liaisonPerdue{err: err}
		}
		return nil, perdue(err)
	}
	avant := l.illisibles
	msgs, err = l.couper(lot)
	if err != nil {
		return nil, err
	}
	// Tout un lot refuse message par message : le serveur ne lit plus rien,
	// ce n'est pas une suite de messages abimes.
	if len(lot) >= 8 && len(msgs) == 0 && l.illisibles-avant == len(lot) {
		l.illisibles = avant
		return nil, &liaisonPerdue{err: es}
	}
	return msgs, nil
}

// couper relit un lot refuse par moities. Un message refuse seul est relu sans
// sa structure (pieces jointes alors inconnues) ; refuse encore, il est
// ecarte : il sera retente a la synchro suivante.
func (l *lecteurDossier) couper(lot []uint32) ([]imap.Message, error) {
	if len(lot) == 1 {
		msgs, err := l.recuperer(lot, true)
		if err == nil {
			return msgs, nil
		}
		es, ok := refus(err)
		if !ok {
			return nil, err
		}
		if _, limite := ralenti(es); limite {
			return nil, err
		}
		l.illisibles++
		return nil, nil
	}
	var out []imap.Message
	for _, moitie := range [][]uint32{lot[:len(lot)/2], lot[len(lot)/2:]} {
		msgs, err := l.recuperer(moitie, false)
		if err != nil {
			es, ok := refus(err)
			if !ok {
				return nil, err
			}
			if _, limite := ralenti(es); limite {
				return nil, err
			}
			if msgs, err = l.couper(moitie); err != nil {
				return nil, err
			}
		}
		out = append(out, msgs...)
	}
	return out, nil
}

// LimiteDeDebit : la synchro s'est arretee parce que le serveur limite encore
// le debit apres plusieurs attentes.
func LimiteDeDebit(err error) bool {
	es, ok := refus(err)
	if !ok {
		return false
	}
	_, limite := ralenti(es)
	return limite
}
