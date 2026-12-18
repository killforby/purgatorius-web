package app

// Signalement de messages a Signal Spam (signal-spam.fr), la plateforme
// francaise de signalement des courriers indesirables et frauduleux.
//
// La personne enregistre une fois l'identifiant et le mot de passe de son
// compte Signal Spam (ecran Administration). Ensuite, pour chaque message
// qu'elle choisit et confirme, l'application lit le message en entier dans
// la boite (lecture seule, sans le marquer comme lu) et l'envoie au service.
// Le message n'est garde nulle part : il passe en memoire, un a la fois.
//
// Ce qui part chez Signal Spam, et nulle part ailleurs : le message complet
// (en-tetes, texte, pieces jointes) et les identifiants Signal Spam. Rien
// n'est ecrit dans la boite. L'historique note l'expediteur de chaque
// message signale, jamais son objet ni son contenu.

import (
	"context"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/historique"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/signalspam"
	"github.com/louis49/purgatorius/internal/synchro"
)

const (
	// signalementsMax : messages signales au plus par confirmation.
	signalementsMax = 20
	// delaiDemandeSignalSpam borne une demande au service.
	delaiDemandeSignalSpam = 90 * time.Second
	// delaiSignalement borne un signalement entier (lecture de la boite et
	// demandes).
	delaiSignalement = 15 * time.Minute
)

// EvSignalement : avancement d'un signalement (ProgressionSignalement).
const EvSignalement = "signalement:progression"

// ProgressionSignalement : messages traites sur le total.
type ProgressionSignalement struct {
	Compte string `json:"compte"`
	Faits  int    `json:"faits"`
	Total  int    `json:"total"`
}

// cleSignalSpam : ou le mot de passe Signal Spam est range. Le nom de compte
// n'est pas l'identifiant Signal Spam : si c'est l'adresse d'une boite, il
// prendrait dans le coffre la place du mot de passe de cette boite.
var cleSignalSpam = secrets.Cle{ID: "signalspam", Adresse: "Signal Spam"}

// Codes propres au signalement.
const (
	// ssAbsent : aucun compte Signal Spam enregistre.
	ssAbsent = "signalspam_absent"
	// ssIdentifiants : le service refuse l'identifiant ou le mot de passe.
	ssIdentifiants = "signalspam_identifiants"
	// ssSaisie : identifiant ou mot de passe inutilisable.
	ssSaisie = "signalspam_saisie"
	// ssReseau : service injoignable.
	ssReseau = "signalspam_reseau"
	// ssReponse : reponse inattendue du service (Detail : son code HTTP).
	ssReponse = "signalspam_reponse"
	// ssTrop : plus de signalementsMax messages choisis.
	ssTrop = "signalspam_trop"
)

// codeSignalSpam traduit une erreur du service. Le detail ne contient jamais
// d'identifiant, de mot de passe ni de message.
func codeSignalSpam(err error) (code, detail string) {
	var reponse *signalspam.ErreurReponse
	var reseau *signalspam.ErreurReseau
	switch {
	case errors.Is(err, signalspam.ErrIdentifiants):
		return ssIdentifiants, ""
	case errors.Is(err, signalspam.ErrSaisie):
		return ssSaisie, ""
	case errors.Is(err, signalspam.ErrTropGros):
		return synchro.BrutTropGros, ""
	case errors.As(err, &reponse):
		return ssReponse, strconv.Itoa(reponse.Code)
	case errors.As(err, &reseau):
		return ssReseau, reseau.Error()
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return synchro.ErreurAnnulee, ""
	}
	return synchro.ErreurAutre, ""
}

// clientSignalSpam : le client du service (le vrai, sauf dans les tests).
func (a *App) clientSignalSpam() *signalspam.Client {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.signalSpam == nil {
		a.signalSpam = signalspam.Nouveau(a.version)
	}
	return a.signalSpam
}

// EtatSignalSpam : le compte Signal Spam enregistre.
type EtatSignalSpam struct {
	// Configure : un identifiant et son mot de passe sont enregistres.
	Configure   bool   `json:"configure"`
	Identifiant string `json:"identifiant"`
}

// identifiantsSignalSpam lit l'identifiant et le mot de passe enregistres.
// ok faux : il en manque un.
func identifiantsSignalSpam() (identifiant, motDePasse string, ok bool) {
	r, err := comptes.Lire()
	if err != nil || r.SignalSpam == "" {
		return "", "", false
	}
	motDePasse, err = secrets.Lire(cleSignalSpam)
	if err != nil || motDePasse == "" {
		return r.SignalSpam, "", false
	}
	return r.SignalSpam, motDePasse, true
}

// EtatSignalSpam dit si un compte Signal Spam est enregistre. Le mot de passe
// n'est jamais rendu.
func (a *App) EtatSignalSpam() EtatSignalSpam {
	identifiant, _, ok := identifiantsSignalSpam()
	return EtatSignalSpam{Configure: ok, Identifiant: identifiant}
}

// ResultatSignalSpam : issue de l'enregistrement ou du controle des
// identifiants Signal Spam.
type ResultatSignalSpam struct {
	// OK : les identifiants sont enregistres (EnregistrerSignalSpam) ou
	// acceptes par le service (TesterSignalSpam).
	OK bool `json:"ok"`
	// Verifie : le service vient d'accepter ces identifiants.
	Verifie bool   `json:"verifie"`
	Code    string `json:"code,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// EnregistrerSignalSpam presente l'identifiant et le mot de passe au service,
// puis les enregistre (le mot de passe au coffre). Refuses par le service :
// rien n'est enregistre. Service injoignable ou reponse inattendue : ils sont
// enregistres sans etre verifies (Verifie faux, Code dit pourquoi), le premier
// signalement dira s'ils conviennent.
func (a *App) EnregistrerSignalSpam(identifiant, motDePasse string) ResultatSignalSpam {
	identifiant = strings.TrimSpace(identifiant)
	if err := signalspam.Valider(identifiant, motDePasse); err != nil {
		return ResultatSignalSpam{Code: ssSaisie}
	}
	ctx, annuler := context.WithTimeout(a.contexte(), delaiDemandeSignalSpam)
	defer annuler()
	res := ResultatSignalSpam{}
	switch err := a.clientSignalSpam().Verifier(ctx, identifiant, motDePasse); {
	case err == nil:
		res.Verifie = true
	case errors.Is(err, signalspam.ErrIdentifiants), errors.Is(err, signalspam.ErrSaisie):
		res.Code, res.Detail = codeSignalSpam(err)
		log.Printf("signal spam : identifiants refuses, rien n'est enregistre")
		return res
	default:
		res.Code, res.Detail = codeSignalSpam(err)
		log.Printf("signal spam : identifiants non verifies (%s %s)", res.Code, strings.TrimPrefix(res.Detail, "Signal Spam injoignable : "))
	}
	if err := secrets.Ecrire(cleSignalSpam, motDePasse); err != nil {
		journaliserCoffre(cleSignalSpam.ID, err)
		return ResultatSignalSpam{Code: synchro.ErreurAutre, Detail: "coffre du systeme"}
	}
	if _, err := comptes.Modifier(func(r *comptes.Registre) error { r.SignalSpam = identifiant; return nil }); err != nil {
		return ResultatSignalSpam{Code: synchro.ErreurAutre, Detail: err.Error()}
	}
	res.OK = true
	return res
}

// TesterSignalSpam presente au service les identifiants enregistres, sans
// rien signaler.
func (a *App) TesterSignalSpam() ResultatSignalSpam {
	identifiant, motDePasse, ok := identifiantsSignalSpam()
	if !ok {
		return ResultatSignalSpam{Code: ssAbsent}
	}
	ctx, annuler := context.WithTimeout(a.contexte(), delaiDemandeSignalSpam)
	defer annuler()
	if err := a.clientSignalSpam().Verifier(ctx, identifiant, motDePasse); err != nil {
		code, detail := codeSignalSpam(err)
		return ResultatSignalSpam{Code: code, Detail: detail}
	}
	return ResultatSignalSpam{OK: true, Verifie: true}
}

// OublierSignalSpam efface l'identifiant et le mot de passe Signal Spam.
func (a *App) OublierSignalSpam() error {
	if err := a.supprimerSecret(cleSignalSpam); err != nil {
		journaliserCoffre(cleSignalSpam.ID, err)
		return errors.New("coffre du systeme : mot de passe non efface")
	}
	_, err := comptes.Modifier(func(r *comptes.Registre) error { r.SignalSpam = ""; return nil })
	return err
}

// LigneSignalement : un message qui serait signale.
type LigneSignalement struct {
	UID        uint32 `json:"uid"`
	Expediteur string `json:"expediteur"`
	Nom        string `json:"nom"`
	Objet      string `json:"objet"`
	Taille     int64  `json:"taille"`
}

// ApercuSignalement : ce qu'un signalement des messages choisis enverrait,
// d'apres le cache.
type ApercuSignalement struct {
	// Configure et Identifiant : le compte Signal Spam enregistre.
	Configure   bool   `json:"configure"`
	Identifiant string `json:"identifiant"`
	// Nombre : messages choisis que le cache connait. Max : nombre accepte
	// par confirmation ; au-dela, Lignes est vide et rien ne peut partir.
	Nombre int                `json:"nombre"`
	Max    int                `json:"max"`
	Taille int64              `json:"taille"`
	Lignes []LigneSignalement `json:"lignes"`
	// TropGros : messages au-dela de la taille acceptee, qui ne partiront pas.
	TropGros int `json:"tropGros"`
}

// compteASignaler rend le compte s'il a une boite rangee par dossiers
// (Outlook, autre messagerie IMAP), qu'elle soit en lecture seule ou non :
// signaler ne fait que lire la boite.
func compteASignaler(id string) (comptes.Compte, error) {
	r, err := comptes.Lire()
	if err != nil {
		return comptes.Compte{}, err
	}
	c, ok := r.Compte(id)
	if !ok || !c.ADossiers() {
		return comptes.Compte{}, errors.New("compte a dossiers inconnu")
	}
	return *c, nil
}

// sansDoublon rend uids sans repetition, dans l'ordre.
func sansDoublon(uids []uint32) []uint32 {
	vus := make(map[uint32]bool, len(uids))
	out := make([]uint32, 0, len(uids))
	for _, u := range uids {
		if !vus[u] {
			vus[u] = true
			out = append(out, u)
		}
	}
	return out
}

// ApercuSignalement decrit, sans contacter ni la boite ni le service, ce que
// SignalerMessages enverrait pour les messages uids.
func (a *App) ApercuSignalement(id string, uids []uint32) (ApercuSignalement, error) {
	ap := ApercuSignalement{Max: signalementsMax, Lignes: []LigneSignalement{}}
	if _, err := compteASignaler(id); err != nil {
		return ap, err
	}
	etat := a.EtatSignalSpam()
	ap.Configure, ap.Identifiant = etat.Configure, etat.Identifiant
	uids = sansDoublon(uids)
	if len(uids) > signalementsMax {
		ap.Nombre = len(uids)
		return ap, nil
	}
	c, err := a.lecteur(id)
	if err != nil {
		return ap, err
	}
	lignes, err := c.Lignes(uids)
	if err != nil {
		return ap, err
	}
	for _, l := range lignes {
		ap.Nombre++
		ap.Taille += l.Taille
		if l.Taille > signalspam.TailleMax {
			ap.TropGros++
		}
		ap.Lignes = append(ap.Lignes, LigneSignalement{UID: l.UID, Expediteur: l.Expediteur, Nom: l.Nom, Objet: l.Objet, Taille: l.Taille})
	}
	return ap, nil
}

// IssueSignalement : ce qu'il est advenu d'un message choisi.
type IssueSignalement struct {
	UID uint32 `json:"uid"`
	// OK : Signal Spam a accepte le signalement.
	OK bool `json:"ok"`
	// Code : pourquoi le message n'a pas ete signale. « absent »,
	// « different », « trop_gros », « illisible » (le message n'a pas ete
	// envoye) ; ou un code du service (signalspam_*).
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// ResultatSignalement : issue de SignalerMessages.
type ResultatSignalement struct {
	// Code : ce qui a empeche ou interrompu le signalement (« ecart », « en_cours »,
	// identifiants refuses, boite illisible...). Vide : chaque message a son
	// issue.
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Acceptes : numeros des messages que le service a acceptes.
	Acceptes []uint32           `json:"acceptes"`
	Issues   []IssueSignalement `json:"issues"`
}

// reponseDuMessage : le service refuse ce message-ci (les suivants peuvent
// encore passer). Toute autre reponse inattendue arrete le signalement : le
// service a un probleme, ou refuse le compte.
func reponseDuMessage(err error) bool {
	var r *signalspam.ErreurReponse
	return errors.As(err, &r) && (r.Code == 400 || r.Code == 413 || r.Code == 422)
}

// SignalerMessages envoie a Signal Spam les messages uids (numeros du cache)
// du compte id, lus en entier dans la boite a l'instant (lecture seule).
// attendu : le nombre de messages affiche a la confirmation ; s'il ne
// correspond plus au cache, rien ne part (code « ecart »). Chaque message est
// verifie avant d'etre lu (il doit etre celui que la derniere synchro a vu) ;
// un message qui ne l'est plus n'est pas envoye. Des identifiants refuses ou
// un service injoignable arretent tout : les messages restants ne sont pas
// tentes.
func (a *App) SignalerMessages(id string, uids []uint32, attendu int) ResultatSignalement {
	res := ResultatSignalement{Acceptes: []uint32{}, Issues: []IssueSignalement{}}
	echec := func(code, detail string) ResultatSignalement {
		res.Code, res.Detail = code, detail
		return res
	}
	compte, err := compteASignaler(id)
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}
	uids = sansDoublon(uids)
	if attendu <= 0 || len(uids) == 0 {
		// Jamais d'envoi sans le nombre que la personne a confirme.
		return echec("ecart", "")
	}
	if len(uids) > signalementsMax {
		return echec(ssTrop, strconv.Itoa(signalementsMax))
	}
	cc, err := a.lecteur(id)
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}
	lignes, err := cc.Lignes(uids)
	if err != nil {
		return echec(synchro.ErreurAutre, err.Error())
	}
	if len(lignes) != attendu || len(lignes) != len(uids) {
		return echec("ecart", "")
	}
	expediteurs := make(map[uint32]string, len(lignes))
	for _, l := range lignes {
		expediteurs[l.UID] = l.Expediteur
	}
	identifiant, motDePasse, ok := identifiantsSignalSpam()
	if !ok {
		return echec(ssAbsent, "")
	}
	a.mu.Lock()
	if a.signalements[id] {
		a.mu.Unlock()
		return echec("en_cours", "")
	}
	a.signalements[id] = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.signalements, id)
		a.mu.Unlock()
	}()

	ctx, annuler := context.WithTimeout(a.contexte(), delaiSignalement)
	defer annuler()
	service := a.clientSignalSpam()
	debut := time.Now()
	total := len(uids)
	a.emettre(EvSignalement, ProgressionSignalement{Compte: id, Total: total})
	var arret error // ce qui a interrompu le signalement
	recevoir := func(m synchro.MessageBrut) error {
		issue := IssueSignalement{UID: m.UID}
		switch {
		case m.Brut == nil:
			// Le message n'a pas ete lu : rien n'est envoye.
			issue.Code = m.Raison
		default:
			dossier := signalspam.DossierAutre
			if m.Indesirable {
				dossier = signalspam.DossierIndesirables
			}
			ctxDemande, fin := context.WithTimeout(ctx, delaiDemandeSignalSpam)
			err := service.Signaler(ctxDemande, identifiant, motDePasse, m.Brut, dossier)
			fin()
			switch {
			case err == nil:
				issue.OK = true
				res.Acceptes = append(res.Acceptes, m.UID)
			case reponseDuMessage(err), errors.Is(err, signalspam.ErrTropGros):
				issue.Code, issue.Detail = codeSignalSpam(err)
			default:
				issue.Code, issue.Detail = codeSignalSpam(err)
				arret = err
			}
			// L'historique : l'expediteur du message, jamais son contenu.
			a.noterDemarche(id, historique.Signalement, expediteurs[m.UID], issue.OK, issue.Code)
		}
		res.Issues = append(res.Issues, issue)
		a.emettre(EvSignalement, ProgressionSignalement{Compte: id, Faits: len(res.Issues), Total: total})
		return arret
	}
	lire := func(frais bool) error {
		return synchro.LireBruts(ctx, cc, a.optionsLecture(compte, frais), uids, signalspam.TailleMax, recevoir)
	}
	err = lire(false)
	if errors.Is(err, imap.ErrAuthentification) && ctx.Err() == nil && jetonRenouvelable(compte) && len(res.Issues) == 0 {
		// Le jeton garde n'est plus accepte : un essai avec un jeton neuf.
		err = lire(true)
	}
	// Ni adresse, ni objet, ni contenu au journal.
	log.Printf("signalement %s : %d acceptes sur %d, en %v", id, len(res.Acceptes), total, time.Since(debut).Round(time.Millisecond))
	switch {
	case err == nil:
	case arret != nil:
		// Le service a arrete le signalement : son code, pas celui de la boite.
		res.Code, res.Detail = codeSignalSpam(arret)
		log.Printf("signalement %s interrompu : %s", id, res.Code)
	default:
		res.Code, res.Detail = a.codeLecture(compte, err), ""
		log.Printf("signalement %s : lecture de la boite en echec : %s (%v)", id, res.Code, err)
	}
	return res
}
