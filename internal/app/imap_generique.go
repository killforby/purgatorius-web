package app

// Comptes IMAP generiques (Orange, Free, Infomaniak, autre serveur). La boite
// se lit dossier par dossier, comme une boite Outlook, mais la connexion se
// fait par identifiant et mot de passe, sur le serveur du compte et sur lui
// seul. Le mot de passe est dans le coffre, a la place du mot de passe
// d'application des comptes Gmail.
//
// Lecture seule par defaut. Les ecritures (corbeille, indesirables, vidages,
// desinscription, expediteurs bloques) ne s'ouvrent que pour une boite dont
// le serveur permet d'ecrire sans rien supposer : il designe lui-meme sa
// corbeille, sait deplacer et supprimer des messages precis
// (generique.EcrituresPossibles). C'est la synchro qui le constate et le note
// au registre (Compte.Ecritures) ; elles passent alors par le meme moteur
// que celles d'une boite Outlook (ecrireOutlook), qui reverifie tout aupres
// du serveur a chaque fois. Les autres boites restent en lecture seule : les
// fonctions d'ecriture les refusent avant toute autre chose, et leurs options
// de session portent LectureSeule (paquet synchro).

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/generique"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/microsoft"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/synchro"
)

// PrereglagesIMAP : fournisseurs dont le serveur est connu (Orange, Free,
// Infomaniak), pour le formulaire d'ajout de compte.
func (a *App) PrereglagesIMAP() []generique.Prereglage { return generique.Prereglages() }

// SaisieIMAP : ce que la personne saisit pour connecter une boite IMAP
// generique.
type SaisieIMAP struct {
	Adresse string `json:"adresse"`
	// Identifiant de connexion ; vide : l'adresse.
	Identifiant string `json:"identifiant"`
	MotDePasse  string `json:"motDePasse"`
	Hote        string `json:"hote"`
	Port        int    `json:"port"` // 0 : 993
}

// ResultatTestIMAP : controle d'une boite IMAP generique (diagnostic compris).
type ResultatTestIMAP struct {
	OK        bool                `json:"ok"`
	Messages  int                 `json:"messages"` // total des dossiers de la carte
	Dossiers  []microsoft.Dossier `json:"dossiers"`
	Capacites []string            `json:"capacites"`
	Accueil   string              `json:"accueil"` // ligne d'accueil du serveur
	Hote      string              `json:"hote"`    // serveur controle, normalise
	Port      int                 `json:"port"`
	// Ce que le serveur sait faire, en vue des ecritures (etape suivante).
	// Deplacement : commande MOVE. SuppressionCiblee : UID EXPUNGE (UIDPLUS).
	Deplacement       bool `json:"deplacement"`
	SuppressionCiblee bool `json:"suppressionCiblee"`
	// CorbeilleDesignee, IndesirablesDesignes : le serveur designe lui-meme
	// ces dossiers (attribut special-use), ils ne sont pas devines d'apres
	// leur nom.
	CorbeilleDesignee    bool `json:"corbeilleDesignee"`
	IndesirablesDesignes bool `json:"indesirablesDesignes"`
	// Ecritures : ce serveur permet les ecritures (corbeille, vidages...) ;
	// sinon la boite restera en lecture seule.
	Ecritures bool   `json:"ecritures"`
	Code      string `json:"code"`
	Detail    string `json:"detail"`
}

// Codes d'erreur propres aux comptes IMAP generiques (traduits cote front).
const (
	erreurIMAPServeur      = "imap_serveur"          // nom de serveur ou port invalide
	erreurIMAPFournisseur  = "imap_fournisseur"      // serveur de Gmail ou d'Outlook
	erreurIMAPAuth         = "imap_authentification" // identifiant ou mot de passe refuse
	erreurIMAPSansMDP      = "imap_sans_mot_de_passe"
	erreurIMAPMDPAbsent    = "imap_mot_de_passe_absent" // plus de mot de passe dans le coffre
	erreurIMAPCertificat   = "imap_certificat"
	erreurIMAPIntrouvable  = "imap_introuvable" // nom de serveur inconnu du DNS
	erreurIMAPReseau       = "imap_reseau"
	erreurIMAPLectureSeule = "imap_lecture_seule"
	erreurIMAPAucunDossier = "imap_aucun_dossier"
	// Le serveur ne designe plus de corbeille au moment d'y ecrire.
	erreurIMAPCorbeilleAbsente = "imap_corbeille_absente"
	detailCompteIMAPInconnu    = "compte IMAP inconnu"
)

// codeErreurIMAP classe une erreur de connexion ou de lecture d'une boite
// IMAP generique pour l'IHM.
func codeErreurIMAP(err error) string {
	var certificat *tls.CertificateVerificationError
	var x509Inconnue x509.UnknownAuthorityError
	var x509Nom x509.HostnameError
	var x509Invalide x509.CertificateInvalidError
	var dns *net.DNSError
	switch {
	case errors.Is(err, context.Canceled):
		return synchro.ErreurAnnulee
	case errors.Is(err, generique.ErrServeur), errors.Is(err, synchro.ErrSansServeur):
		return erreurIMAPServeur
	case errors.Is(err, generique.ErrAutreFournisseur):
		return erreurIMAPFournisseur
	case errors.Is(err, imap.ErrAuthentification):
		return erreurIMAPAuth
	case errors.Is(err, imap.ErrSansMotDePasse):
		return erreurIMAPSansMDP
	case errors.Is(err, secrets.ErrAbsent):
		return erreurIMAPMDPAbsent
	case errors.Is(err, synchro.ErrLectureSeule):
		return erreurIMAPLectureSeule
	case errors.Is(err, synchro.ErrAucunDossier):
		return erreurIMAPAucunDossier
	case errors.Is(err, synchro.ErrCorbeilleAbsente):
		return erreurIMAPCorbeilleAbsente
	case errors.As(err, &certificat), errors.As(err, &x509Inconnue), errors.As(err, &x509Nom), errors.As(err, &x509Invalide):
		return erreurIMAPCertificat
	case errors.As(err, &dns) && dns.IsNotFound:
		return erreurIMAPIntrouvable
	}
	if c := synchro.CodeErreur(err); c != synchro.ErreurReseau {
		return c
	}
	return erreurIMAPReseau
}

// TesterConnexionIMAP controle une boite IMAP generique avec ce qui vient
// d'etre saisi : connexion au serveur, dossiers et nombres de messages, en
// lecture seule. Rien n'est enregistre. A appeler avant AjouterCompte.
func (a *App) TesterConnexionIMAP(s SaisieIMAP) ResultatTestIMAP {
	adresse := comptes.NormaliserAdresse(s.Adresse)
	if !comptes.AdresseValide(adresse) {
		return ResultatTestIMAP{Code: "adresse_invalide"}
	}
	hote, port, err := generique.ValiderServeur(s.Hote, s.Port)
	if err != nil {
		return ResultatTestIMAP{Code: codeErreurIMAP(err), Detail: err.Error()}
	}
	identifiant := strings.TrimSpace(s.Identifiant)
	if identifiant == "" {
		identifiant = adresse
	}
	return a.controlerBoiteIMAP(identifiant, s.MotDePasse, hote, port)
}

// VerifierCompteIMAP controle la boite d'un compte IMAP enregistre, avec le
// mot de passe du coffre, comme TesterConnexionIMAP.
func (a *App) VerifierCompteIMAP(id string) ResultatTestIMAP {
	c, err := compteIMAP(id)
	if err != nil {
		return ResultatTestIMAP{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	mdp, err := secrets.Lire(secrets.Cle{ID: c.ID, Adresse: c.Adresse})
	if err != nil {
		return ResultatTestIMAP{Code: codeErreurIMAP(err), Detail: err.Error()}
	}
	return a.controlerBoiteIMAP(c.IdentifiantIMAP(), mdp, c.Hote, c.Port)
}

// compteIMAP rend le compte s'il existe et que c'est une boite IMAP
// generique.
func compteIMAP(id string) (comptes.Compte, error) {
	r, err := comptes.Lire()
	if err != nil {
		return comptes.Compte{}, err
	}
	c, ok := r.Compte(id)
	if !ok || c.Fournisseur() != comptes.FournisseurIMAP {
		return comptes.Compte{}, errors.New(detailCompteIMAPInconnu)
	}
	return *c, nil
}

func (a *App) controlerBoiteIMAP(identifiant, motDePasse, hote string, port int) ResultatTestIMAP {
	if motDePasse == "" {
		return ResultatTestIMAP{Code: erreurIMAPAuth, Hote: hote, Port: port}
	}
	ctx, annuler := context.WithTimeout(a.contexte(), 90*time.Second)
	defer annuler()
	b, err := generique.Tester(ctx, generique.Options{Identifiant: identifiant, MotDePasse: motDePasse, Hote: hote, Port: port, Connecter: a.connecterIMAP})
	if err != nil {
		code := codeErreurIMAP(err)
		log.Printf("imap : controle de la boite en echec sur %s : %s", serveurJournal(hote), code)
		return ResultatTestIMAP{Code: code, Detail: err.Error(), Hote: hote, Port: port}
	}
	res := ResultatTestIMAP{OK: true, Messages: b.Messages, Dossiers: b.Dossiers, Capacites: b.Capacites, Accueil: b.Accueil, Hote: hote, Port: port}
	for _, c := range b.Capacites {
		switch strings.ToUpper(c) {
		case "MOVE":
			res.Deplacement = true
		case "UIDPLUS":
			res.SuppressionCiblee = true
		}
	}
	for _, d := range b.Dossiers {
		if d.Devine || !d.Compte {
			continue
		}
		switch d.Role {
		case microsoft.RoleCorbeille:
			res.CorbeilleDesignee = true
		case microsoft.RoleIndesirables:
			res.IndesirablesDesignes = true
		}
	}
	res.Ecritures = generique.EcrituresPossibles(b.Dossiers, b.Capacites)
	journaliserBoiteIMAP(hote, b)
	return res
}

// serveurJournal : nom d'un serveur pour le journal. Seuls les serveurs des
// fournisseurs connus sont nommes ; un serveur saisi a la main peut porter un
// nom de domaine personnel.
func serveurJournal(hote string) string {
	for _, p := range generique.Prereglages() {
		if p.Hote == hote {
			return hote
		}
	}
	return "(serveur saisi)"
}

// journaliserBoiteIMAP note le diagnostic d'une boite IMAP generique :
// accueil et capacites du serveur, role, attributs et taille de chaque
// dossier. Comme pour Outlook, le nom n'est note que pour les dossiers
// reconnus ; ceux que la personne a crees restent anonymes.
func journaliserBoiteIMAP(hote string, b microsoft.Bilan) {
	log.Printf("imap : boite controlee sur %s, %d messages dans %d dossiers ; accueil : %q ; capacites : %s",
		serveurJournal(hote), b.Messages, len(b.Dossiers), b.Accueil, strings.Join(b.Capacites, " "))
	for _, d := range b.Dossiers {
		nom := "(sans role)"
		if d.Role != microsoft.RoleAutre {
			nom = strconv.Quote(d.Nom)
		}
		log.Printf("imap : dossier %s role=%q devine=%v attributs=%v messages=%d carte=%v", nom, d.Role, d.Devine, d.Attributs, d.Messages, d.Compte)
	}
}

// ecrituresOuvertes : les ecritures par dossier (ecrireOutlook) sont
// permises dans la boite de ce compte. Toujours pour une boite Outlook ; pour
// une boite IMAP generique, seulement si la derniere synchro a constate que
// son serveur les permet (Compte.Ecritures). Jamais pour Gmail, qui a son
// propre chemin.
func ecrituresOuvertes(c comptes.Compte) bool {
	switch c.Fournisseur() {
	case comptes.FournisseurMicrosoft:
		return true
	case comptes.FournisseurIMAP:
		return c.Ecritures
	}
	return false
}

// refusLectureSeule : le compte est une boite IMAP generique en lecture
// seule (son serveur ne permet pas les ecritures, ou aucune synchro ne l'a
// encore constate). Rend alors le refus a renvoyer tel quel : il precede
// tout le reste d'une ecriture (pas de synchro arretee, rien a l'historique,
// aucun evenement).
func refusLectureSeule(id string) (ResultatCorbeille, bool) {
	r, err := comptes.Lire()
	if err != nil {
		return ResultatCorbeille{}, false
	}
	if c, ok := r.Compte(id); ok && c.Fournisseur() == comptes.FournisseurIMAP && !c.Ecritures {
		return ResultatCorbeille{Code: erreurIMAPLectureSeule, Detail: synchro.ErrLectureSeule.Error()}, true
	}
	return ResultatCorbeille{}, false
}

// noterEcrituresIMAP range au registre ce que la synchro vient de constater
// du serveur d'une boite IMAP generique : ses ecritures sont possibles ou
// non. Rien n'est ecrit si rien ne change.
func (a *App) noterEcrituresIMAP(id string, possibles bool) {
	aNoter := func(r *comptes.Registre) *comptes.Compte {
		c, ok := r.Compte(id)
		if !ok || c.Fournisseur() != comptes.FournisseurIMAP || c.Ecritures == possibles {
			return nil
		}
		return c
	}
	// Le plus souvent rien ne change : le registre n'est alors pas reecrit.
	if r, err := comptes.Lire(); err != nil || aNoter(&r) == nil {
		return
	}
	change := false
	_, err := comptes.Modifier(func(r *comptes.Registre) error {
		if c := aNoter(r); c != nil {
			c.Ecritures, change = possibles, true
		}
		return nil
	})
	if err != nil {
		log.Printf("imap : ecritures de %s non notees : %v", id, err)
		return
	}
	switch {
	case change && possibles:
		log.Printf("imap : ecritures ouvertes pour %s (le serveur designe sa corbeille, sait deplacer et supprimer)", id)
	case change:
		log.Printf("imap : ecritures fermees pour %s (le serveur ne designe plus sa corbeille, ou ne sait plus deplacer ou supprimer)", id)
	}
}

// optionsEcriture : session d'ecriture dans la boite a dossiers du compte.
// Boite Outlook : par jeton. Boite IMAP generique : par mot de passe, et
// verrouillee en lecture seule tant que ses ecritures ne sont pas ouvertes.
func (a *App) optionsEcriture(c comptes.Compte) synchro.OptionsDossiers {
	if c.Fournisseur() == comptes.FournisseurIMAP {
		opt := a.optionsIMAP(c)
		opt.LectureSeule = !c.Ecritures
		return opt
	}
	return synchro.OptionsDossiers{
		Adresse:   c.Adresse,
		Jeton:     func(ctx context.Context) (string, error) { return a.jetonMicrosoft(ctx, c) },
		Connecter: a.connecterIMAP,
	}
}

// optionsIMAP : session de lecture de la boite IMAP generique du compte. Le
// mot de passe est lu dans le coffre a chaque connexion et ne part que vers le
// serveur du compte. LectureSeule : aucune ecriture n'est possible avec ces
// options (voir optionsEcriture).
func (a *App) optionsIMAP(c comptes.Compte) synchro.OptionsDossiers {
	opt := synchro.OptionsDossiers{
		Adresse: c.Adresse, Identifiant: c.IdentifiantIMAP(), Hote: c.Hote, Port: c.Port,
		MotDePasse: func(context.Context) (string, error) { return motDePasseBoite(c) },
		Connecter:  a.connecterIMAP, Classer: generique.Classer(c.Hote), LectureSeule: true,
	}
	if c.Rebut {
		// Vue « spam et corbeille » d'un compte Gmail : ces deux dossiers
		// seulement (gmail_rebut.go), et la session ouverte comme celle de
		// la synchro du compte.
		opt.Classer = classerRebut
		opt.MotDePasseGmail = true
	}
	return opt
}

// lectureIMAP : synchro d'une boite IMAP generique, dossier par dossier.
// Chaque passe note au registre si le serveur permet les ecritures (voir
// noterEcrituresIMAP). dossiers : les expediteurs bloques ne sont appliques
// apres la synchro (une ecriture) que si elles etaient deja ouvertes.
func (a *App) lectureIMAP(c comptes.Compte) lecture {
	return lecture{
		lancer: func(ctx context.Context, cc *cache.Cache, _ func() error, rappel func(synchro.Progression)) (synchro.Bilan, error) {
			opt := a.optionsIMAP(c)
			if !c.Rebut {
				opt.Inventaire = func(dossiers []microsoft.Dossier, capacites []string) {
					a.noterEcrituresIMAP(c.ID, generique.EcrituresPossibles(dossiers, capacites))
				}
			}
			return synchro.LancerDossiers(ctx, cc, opt, rappel)
		},
		code:     codeErreurIMAP,
		dossiers: c.Ecritures,
	}
}

// optionsLecture : session de lecture (apercu, recherche dans le texte) de la
// boite a dossiers du compte, Outlook ou IMAP generique. frais : jeton d'acces
// neuf (Outlook seulement).
func (a *App) optionsLecture(c comptes.Compte, frais bool) synchro.OptionsDossiers {
	switch c.Fournisseur() {
	case comptes.FournisseurIMAP:
		return a.optionsIMAP(c)
	case comptes.FournisseurGmail:
		// Le mot de passe d'application ne part que vers le serveur de Gmail
		// (Hote laisse vide), et rien ne s'ecrit avec ces options.
		return synchro.OptionsDossiers{
			Adresse: c.Adresse, Gmail: true, LectureSeule: true,
			MotDePasse: func(context.Context) (string, error) {
				return secrets.Lire(secrets.Cle{ID: c.ID, Adresse: c.Adresse})
			},
			Connecter: a.connecterIMAP,
		}
	}
	return synchro.OptionsDossiers{
		Adresse:   c.Adresse,
		Jeton:     func(ctx context.Context) (string, error) { return a.jetonPourApercu(ctx, c, frais) },
		Connecter: a.connecterIMAP,
	}
}

// codeLecture classe une erreur de lecture de la boite du compte.
func (a *App) codeLecture(c comptes.Compte, err error) string {
	switch c.Fournisseur() {
	case comptes.FournisseurIMAP:
		return codeErreurIMAP(err)
	case comptes.FournisseurGmail:
		return synchro.CodeErreur(err)
	}
	return a.lectureMicrosoft(c).code(err)
}

// desinscriptionOuverte : la desinscription et le suivi des lettres
// d'information sont proposes pour la boite de ce compte. Ils ne font que
// lire la boite : une boite Gmail les a, comme une boite Outlook ; une boite
// IMAP generique les a avec ses ecritures (ecrituresOuvertes).
func desinscriptionOuverte(c comptes.Compte) bool {
	return c.Fournisseur() == comptes.FournisseurGmail || ecrituresOuvertes(c)
}

// compteALettres rend le compte s'il existe et que la desinscription y est
// proposee (desinscriptionOuverte).
func compteALettres(id string) (comptes.Compte, error) {
	r, err := comptes.Lire()
	if err != nil {
		return comptes.Compte{}, err
	}
	c, ok := r.Compte(id)
	if !ok || !desinscriptionOuverte(*c) {
		return comptes.Compte{}, errors.New("compte inconnu")
	}
	return *c, nil
}

// jetonRenouvelable : apres un refus d'authentification, un nouvel essai avec
// un jeton neuf a un sens (Outlook). Jamais pour une boite a mot de passe : le
// meme mot de passe serait refuse une seconde fois, et des refus repetes
// peuvent faire bloquer la boite par son fournisseur.
func jetonRenouvelable(c comptes.Compte) bool {
	return c.Fournisseur() == comptes.FournisseurMicrosoft
}
