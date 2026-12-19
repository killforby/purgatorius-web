package app

// Expediteurs bloques d'une boite Outlook. La liste des expediteurs bloques
// d'Outlook n'est pas accessible en IMAP : Purgatorius tient la sienne, par
// compte, gardee avec le Purgatoire. Apres chaque synchro reussie, les
// messages de ces expediteurs arrives dans la boite de reception depuis leur
// blocage partent au courrier indesirable, par le meme deplacement verifie
// que « Mettre en indesirables ».
//
// C'est la seule ecriture que l'application fait sans confirmation a chaque
// fois. Elle est bornee : au-dela de plafondBlocage messages d'un coup, rien
// ne part et la personne doit confirmer. Chaque application est inscrite au
// journal et annoncee a l'ecran (EvBlocages).

import (
	"errors"
	"log"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/historique"
	"github.com/louis49/purgatorius/internal/synchro"
)

const (
	// plafondBlocage : nombre de messages que les blocages peuvent deplacer
	// d'un coup sans confirmation. C'est la valeur par defaut du reglage
	// (comptes.Reglages.PlafondBlocage), qui peut la baisser, jamais la
	// depasser.
	plafondBlocage = comptes.PlafondBlocageDefaut
	// journalAffiche : lignes du journal rendues a l'ecran.
	journalAffiche = 50
	// EvBlocages : evenement emis quand les blocages ont deplace des
	// messages, attendent une confirmation ou ont echoue.
	EvBlocages = "blocages:fin"
)

// ResultatBlocages : ce qu'une application des blocages a fait.
type ResultatBlocages struct {
	Compte string `json:"compte"`
	// Deplaces : messages partis au courrier indesirable ; Expediteurs : de
	// combien d'expediteurs (0 si le deplacement n'a ete que partiel).
	Deplaces    int `json:"deplaces"`
	Expediteurs int `json:"expediteurs"`
	// Refuses : messages que le serveur n'a pas laisse partir, ou qui ne
	// correspondaient plus a ce que la synchro avait lu ; ils restent en
	// place et seront retentes a la synchro suivante.
	Refuses int `json:"refuses"`
	// EnAttente : messages qui attendent une confirmation (plus de
	// plafondBlocage d'un coup) ; rien n'a ete deplace.
	EnAttente int `json:"enAttente"`
	// Code : vide si tout s'est bien passe ; sinon comme ResultatCorbeille.
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// compteOutlook rend le compte s'il existe et que la mise en indesirables et
// les expediteurs bloques y sont proposes : une boite Outlook, une boite IMAP
// generique dont le serveur permet les ecritures, ou une boite Gmail
// (blocagesOuverts).
func compteOutlook(id string) (comptes.Compte, error) {
	r, err := comptes.Lire()
	if err != nil {
		return comptes.Compte{}, err
	}
	c, ok := r.Compte(id)
	if !ok || !blocagesOuverts(*c) {
		return comptes.Compte{}, errors.New("compte Microsoft inconnu")
	}
	return *c, nil
}

// compteAVider rend le compte dont un dossier peut etre vide : une boite a
// dossiers ou les ecritures sont ouvertes, ou la vue « spam et corbeille »
// d'un compte Gmail. Pas une boite Gmail elle-meme : son spam et sa corbeille
// ne sont pas dans son cache.
func compteAVider(id string) (comptes.Compte, error) {
	r, err := comptes.Lire()
	if err != nil {
		return comptes.Compte{}, err
	}
	c, ok := r.Vue(id)
	if !ok || !(c.Rebut || ecrituresOuvertes(c)) {
		return comptes.Compte{}, errors.New("compte Microsoft inconnu")
	}
	return c, nil
}

// LigneBlocage : un expediteur des messages choisis, avant de le bloquer.
type LigneBlocage struct {
	Adresse  string `json:"adresse"`
	Nom      string `json:"nom"`
	Messages int    `json:"messages"`
	// Deja : cet expediteur est deja bloque.
	Deja bool `json:"deja"`
}

// ApercuBlocage : les expediteurs des messages choisis (expediteursMax au
// plus ; Autres compte ceux qui depassent).
type ApercuBlocage struct {
	Lignes []LigneBlocage `json:"lignes"`
	Autres int            `json:"autres"`
}

// ApercuBlocageOutlook rend, sans contacter le serveur, les expediteurs des
// messages uids : ceux que BloquerExpediteursOutlook bloquerait.
func (a *App) ApercuBlocageOutlook(id string, uids []uint32) (ApercuBlocage, error) {
	ap := ApercuBlocage{Lignes: []LigneBlocage{}}
	compte, err := compteOutlook(id)
	if err != nil {
		return ap, err
	}
	c, err := a.lecteur(id)
	if err != nil {
		return ap, err
	}
	expediteurs, autres, err := c.ExpediteursDe(uids, expediteursMax, compte.Adresse)
	if err != nil {
		return ap, err
	}
	bloques, err := c.Bloques()
	if err != nil {
		return ap, err
	}
	deja := map[string]bool{}
	for _, b := range bloques {
		deja[b.Adresse] = true
	}
	for _, e := range expediteurs {
		ap.Lignes = append(ap.Lignes, LigneBlocage{Adresse: e.Adresse, Nom: e.Nom, Messages: e.Messages, Deja: deja[e.Adresse]})
	}
	ap.Autres = autres
	return ap, nil
}

// BloquerExpediteursOutlook ajoute les adresses aux expediteurs bloques du
// compte, a compter de maintenant, et rend le nombre de nouveaux blocages.
// Les messages deja recus ne bougent pas. L'adresse du compte et ce qui
// n'est pas une adresse sont ignores.
func (a *App) BloquerExpediteursOutlook(id string, adresses []string) (int, error) {
	compte, err := compteOutlook(id)
	if err != nil {
		return 0, err
	}
	c, err := a.lecteur(id)
	if err != nil {
		return 0, err
	}
	maintenant := time.Now()
	nouveaux := 0
	for _, adresse := range adresses {
		adresse = comptes.NormaliserAdresse(adresse)
		if !comptes.AdresseValide(adresse) || adresse == comptes.NormaliserAdresse(compte.Adresse) {
			continue
		}
		nom := ""
		if connus, err := c.ExpediteursNommes([]string{adresse}, ""); err == nil && len(connus) == 1 {
			nom = connus[0].Nom
		}
		nouveau, err := c.Bloquer(adresse, nom, maintenant)
		if err != nil {
			return nouveaux, err
		}
		if nouveau {
			nouveaux++
			a.noter(historique.Entree{Compte: id, Action: historique.Bloque, Mode: historique.Manuel, Issue: historique.Fait, Qui: adresse})
		}
	}
	if nouveaux > 0 {
		// Ni l'adresse ni le nom ne vont au journal de l'application.
		log.Printf("blocage %s : %d expediteur(s) ajoute(s)", id, nouveaux)
	}
	return nouveaux, nil
}

// DebloquerExpediteurOutlook retire l'adresse des expediteurs bloques. Ce qui
// est deja parti au courrier indesirable y reste.
func (a *App) DebloquerExpediteurOutlook(id, adresse string) error {
	if _, err := compteOutlook(id); err != nil {
		return err
	}
	c, err := a.lecteur(id)
	if err != nil {
		return err
	}
	adresse = comptes.NormaliserAdresse(adresse)
	etait, err := c.Debloquer(adresse)
	if err == nil && etait {
		a.noter(historique.Entree{Compte: id, Action: historique.Debloque, Mode: historique.Manuel, Issue: historique.Fait, Qui: adresse})
	}
	return err
}

// EtatBlocages : les expediteurs bloques du compte, le journal, et ce qui
// attend une confirmation.
type EtatBlocages struct {
	Bloques []cache.Bloque        `json:"bloques"`
	Journal []cache.EntreeBlocage `json:"journal"`
	// EnAttente : messages a deplacer qui depassent Plafond ; ils attendent
	// AppliquerBlocagesOutlook.
	EnAttente int `json:"enAttente"`
	Plafond   int `json:"plafond"`
}

// BlocagesOutlook rend l'etat des blocages du compte, sans contacter le
// serveur.
func (a *App) BlocagesOutlook(id string) (EtatBlocages, error) {
	plafond := reglages().PlafondBlocage
	e := EtatBlocages{Bloques: []cache.Bloque{}, Journal: []cache.EntreeBlocage{}, Plafond: plafond}
	if _, err := compteOutlook(id); err != nil {
		return e, err
	}
	c, err := a.lecteur(id)
	if err != nil {
		return e, err
	}
	if e.Bloques, err = c.Bloques(); err != nil {
		return e, err
	}
	if e.Journal, err = c.JournalBlocages(journalAffiche); err != nil {
		return e, err
	}
	lots, err := c.ABloquer()
	if err != nil {
		return e, err
	}
	if n := compterBloques(lots); n > plafond {
		e.EnAttente = n
	}
	return e, nil
}

func compterBloques(lots []cache.MessagesBloques) int {
	n := 0
	for _, l := range lots {
		n += len(l.UIDs)
	}
	return n
}

// AppliquerBlocagesOutlook applique les blocages du compte, plafond leve : la
// confirmation de la personne quand trop de messages attendaient.
func (a *App) AppliquerBlocagesOutlook(id string) ResultatBlocages {
	return a.appliquerBlocages(id, true)
}

// blocagesAAppliquer : en fin de synchro (cc : la base de la synchro), y
// a-t-il des messages d'expediteurs bloques a deplacer ? Faux juste apres une
// application : la synchro de rattrapage qu'elle a lancee n'en declenche pas
// une seconde.
func (a *App) blocagesAAppliquer(id string, cc *cache.Cache) bool {
	a.mu.Lock()
	fait := a.blocageFait[id]
	delete(a.blocageFait, id)
	a.mu.Unlock()
	if fait {
		return false
	}
	lots, err := cc.ABloquer()
	if err != nil {
		log.Printf("blocage %s : lecture impossible (%v)", id, err)
		return false
	}
	return len(lots) > 0
}

// oublierBlocages : le compte part.
func (a *App) oublierBlocages(id string) {
	a.mu.Lock()
	delete(a.blocageFait, id)
	a.mu.Unlock()
}

// appliquerBlocages deplace au courrier indesirable les messages des
// expediteurs bloques arrives dans la boite de reception depuis leur blocage.
// Sans confirme, rien ne part au-dela de plafondBlocage messages. Le
// deplacement est celui de MettreEnIndesirablesOutlook : chaque message est
// verifie sur le serveur, rien n'est supprime.
func (a *App) appliquerBlocages(id string, confirme bool) ResultatBlocages {
	// (Boite Gmail : le courrier indesirable est son spam.)
	res := ResultatBlocages{Compte: id}
	echec := func(code, detail string) ResultatBlocages {
		res.Code, res.Detail = code, detail
		a.emettre(EvBlocages, res)
		return res
	}
	if _, err := compteOutlook(id); err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}
	c, err := a.lecteur(id)
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}
	lots, err := c.ABloquer()
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}
	total := compterBloques(lots)
	if total == 0 {
		return res
	}
	if total > reglages().PlafondBlocage && !confirme {
		res.EnAttente, res.Expediteurs = total, len(lots)
		log.Printf("blocage %s : %d messages a deplacer, confirmation attendue", id, total)
		a.emettre(EvBlocages, res)
		return res
	}
	uids := make([]uint32, 0, total)
	parAdresse := map[string]int{}
	for _, l := range lots {
		uids = append(uids, l.UIDs...)
		parAdresse[l.Adresse] = len(l.UIDs)
	}
	// La synchro de rattrapage que l'ecriture lance n'appliquera pas les
	// blocages une seconde fois. Une boite Gmail n'en a pas : ses messages
	// partis sortent du cache pendant l'ecriture.
	rattrapage := !estGmail(id)
	if rattrapage {
		a.mu.Lock()
		a.blocageFait[id] = true
		a.mu.Unlock()
	}
	r := a.mettreEnIndesirables(id, uids, total, actionBlocage)
	if rattrapage && r.Deplaces+r.Absents == 0 {
		// Rien n'a bouge : pas de synchro de rattrapage a ignorer.
		a.mu.Lock()
		delete(a.blocageFait, id)
		a.mu.Unlock()
	}
	res.Deplaces, res.Refuses, res.Code, res.Detail = r.Deplaces, r.Refuses+r.Ambigus, r.Code, r.Detail
	// A l'historique : qui, quand un seul expediteur est concerne ; lance par
	// la synchro, ou confirme a l'ecran.
	mode, qui := historique.Auto, ""
	if confirme {
		mode = historique.Manuel
	}
	if len(lots) == 1 {
		qui = lots[0].Adresse
	}
	a.noterEcriture(id, historique.BlocageDeplace, mode, r, qui)
	if r.Deplaces > 0 {
		if r.Deplaces == total {
			res.Expediteurs = len(lots)
		} else {
			// Deplacement partiel : on ne sait pas dire de qui.
			parAdresse = map[string]int{"": r.Deplaces}
		}
		if err := c.NoterBlocages(time.Now(), parAdresse); err != nil {
			log.Printf("blocage %s : journal non ecrit (%v)", id, err)
		}
	}
	if r.Code == "en_cours" && r.Deplaces == 0 {
		// Une autre ecriture occupe le compte : la prochaine synchro
		// reessaiera, sans rien annoncer.
		return res
	}
	a.emettre(EvBlocages, res)
	return res
}
