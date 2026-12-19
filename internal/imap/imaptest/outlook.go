package imaptest

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/imap"
)

// Outlook : faux serveur Outlook.com pour les tests. A la difference de la
// fausse boite Gmail : connexion par AUTHENTICATE XOAUTH2 (jamais LOGIN),
// plusieurs dossiers sans « Tous les messages », ni X-GM-EXT-1 ni CONDSTORE.
type Outlook struct {
	mu sync.Mutex
	// Adresse et Jeton attendus ("" : tout est accepte).
	Adresse, Jeton string
	// SansSASLIR : SASL-IR n'est pas annonce, la reponse SASL doit suivre un
	// defi « + ».
	SansSASLIR bool
	// SansXOAUTH2 : le mecanisme n'est pas annonce.
	SansXOAUTH2 bool
	// DefiErreur : un refus passe d'abord par un defi d'erreur (JSON en
	// base64), auquel le client doit repondre par une ligne vide.
	DefiErreur bool
	Dossiers   []DossierOutlook
	// CoupureFetch : coupe la connexion au debut du n-ieme UID FETCH de
	// messages (1 = le premier), toutes sessions confondues ; 0 : jamais.
	// Simule une synchro interrompue (reseau, session fermee par le serveur).
	CoupureFetch int
	// CoupureToujours : coupe la connexion a chaque UID FETCH de messages.
	CoupureToujours bool
	// CoupureInventaire : coupe la connexion a chaque UID SEARCH.
	CoupureInventaire bool
	// Lenteur : attente avant de repondre a chaque UID FETCH de messages (et
	// a la lecture de la structure d'un message, pour l'apercu).
	Lenteur time.Duration
	// RechercheUTF8 : le serveur accepte SEARCH CHARSET UTF-8. Faux par
	// defaut, comme Exchange (« NO [BADCHARSET (US-ASCII)] »).
	RechercheUTF8 bool
	// RechercheSansAccents : la recherche dans le texte ignore les accents
	// (« reunion » trouve « réunion »), comme un index de contenu.
	RechercheSansAccents bool
	// Limites : nombre de UID FETCH de messages a venir que le serveur refuse
	// pour limitation de debit (« Request is throttled »).
	Limites int
	// PerteSession : au n-ieme UID FETCH de messages (meme compte que
	// CoupureFetch), la session se degrade comme sur Exchange : ce FETCH et
	// toutes les commandes suivantes de la session sont refuses (BAD), sans
	// que la connexion soit coupee. 0 : jamais.
	PerteSession int

	// MotDePasse : boite IMAP generique (Orange, Free...). Non vide : la
	// session s'ouvre par AUTHENTICATE PLAIN ou par LOGIN, avec Identifiant
	// (Adresse si vide) et ce mot de passe ; XOAUTH2 n'est pas annonce.
	MotDePasse  string
	Identifiant string
	// SansPlain : AUTH=PLAIN n'est pas annonce, reste LOGIN.
	SansPlain bool
	// LoginInterdit : LOGINDISABLED est annonce, LOGIN est refuse (BAD).
	LoginInterdit bool
	// Accueil : texte de la ligne d'accueil ("" : celle d'Exchange).
	Accueil string
	// Capacites : capacites annoncees en plus du mode de connexion ("" :
	// celles d'Exchange). Avec CONDSTORE, EXAMINE accepte « (CONDSTORE) ».
	Capacites string
	// Separateur de hierarchie rendu par LIST ("/" par defaut).
	Separateur string
	// Gmail : le serveur joue une boite Gmail. X-GM-EXT-1 est annonce, et la
	// lecture des messages rend leurs X-GM-MSGID, X-GM-THRID et X-GM-LABELS
	// quand ils sont demandes (synchro de « Tous les messages »). A regler
	// avec MotDePasse (mot de passe d'application) et un dossier d'attribut
	// \All.
	Gmail bool
	// Categories : reponses aux recherches X-GM-RAW de la synchro de Gmail
	// (ex. "category:promotions" -> UID de « Tous les messages »).
	Categories map[string][]uint32

	fetchs    int
	sessions  int
	commandes []string
	recus     []string // mots de passe recus, dans l'ordre (boite generique)
}

// MotsDePasseRecus : mots de passe que le serveur a recus (PLAIN ou LOGIN),
// dans l'ordre, pour verifier qu'ils arrivent tels qu'ils ont ete saisis.
func (o *Outlook) MotsDePasseRecus() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.recus...)
}

// Sessions : nombre de connexions recues.
func (o *Outlook) Sessions() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.sessions
}

// Modifier change la boite (dossiers, messages, reglages) sous verrou, comme
// une action faite ailleurs entre deux synchros.
func (o *Outlook) Modifier(f func(o *Outlook)) {
	o.mu.Lock()
	defer o.mu.Unlock()
	f(o)
}

// Dossier renvoie le dossier nom (pointeur dans la boite), ou nil. A
// n'utiliser que depuis Modifier ou hors de toute session.
func (o *Outlook) Dossier(nom string) *DossierOutlook {
	for i := range o.Dossiers {
		if o.Dossiers[i].Nom == nom {
			return &o.Dossiers[i]
		}
	}
	return nil
}

// DossierOutlook : un dossier de la fausse boite Outlook.
type DossierOutlook struct {
	// Nom tel que le serveur l'envoie (UTF-7 modifie pour les accents).
	Nom string
	// Attributs de LIST, ex. `\HasNoChildren \Trash`.
	Attributs string
	// Messages : nombre de messages annonce quand Contenu est vide (controle
	// de la boite, qui ne lit aucun message).
	Messages    int
	UIDValidity uint32
	// RefusStatus : STATUS repond NO pour ce dossier.
	RefusStatus bool
	// Contenu : messages du dossier (UID, Taille, Date, Lu, De, A, Objet, PJ ;
	// les champs propres a Gmail sont ignores).
	Contenu []Message
	// SansStructure : UID dont le serveur ne sait pas calculer BODYSTRUCTURE.
	// Un FETCH qui la demande pour l'un d'eux est refuse en entier (NO).
	SansStructure map[uint32]bool
	// Illisibles : UID qu'aucun FETCH de messages ne peut lire (NO).
	Illisibles map[uint32]bool
	// Fatals : UID dont la lecture fait tomber la connexion (le serveur coupe
	// au lieu de repondre), seuls ou dans un lot.
	Fatals map[uint32]bool
	// Malformes : UID pour lesquels le serveur envoie une reponse abimee
	// (liste jamais fermee), puis conclut normalement.
	Malformes map[uint32]bool
	// RefusEcriture : UID que le serveur refuse de deplacer ou de supprimer.
	// Une commande (UID MOVE, UID STORE) qui en contient un est refusee en
	// entier (NO), rien n'est fait.
	RefusEcriture map[uint32]bool
	// RefusSelect : le dossier ne s'ouvre pas en ecriture (SELECT : NO).
	RefusSelect bool
	// RefusRecherche : SEARCH BODY repond NO dans ce dossier.
	RefusRecherche bool
	// Corps : contenu servi a l'apercu d'un message, par UID. Sans entree, le
	// message a un texte simple (et la piece jointe piece.pdf si PJ > 0).
	Corps map[uint32]CorpsOutlook

	marques map[uint32]bool // drapeau \Deleted
	suivant uint32          // prochain UID attribue (jamais reutilise)
}

// CorpsOutlook : structure et contenu d'un message, pour l'apercu.
type CorpsOutlook struct {
	// Structure : BODYSTRUCTURE tel que le serveur l'envoie.
	Structure string
	// Parties : numero de partie -> contenu brut (encode pour le transfert).
	// La partie "" est le message entier (repli quand la structure est
	// refusee, voir SansStructure).
	Parties map[string]string
}

// corpsDe rend le contenu d'un message : celui du dossier, sinon un texte
// simple qui cite l'objet.
func (d DossierOutlook) corpsDe(m Message) CorpsOutlook {
	if c, ok := d.Corps[m.UID]; ok {
		return c
	}
	texte := "Bonjour,\r\n\r\nCeci est le message \u00ab " + m.Objet + " \u00bb.\r\n\r\nBonne journ\u00e9e\r\n"
	structure := fmt.Sprintf(`("text" "plain" ("charset" "utf-8") NIL NIL "8bit" %d 5 NIL NIL NIL)`, len(texte))
	if m.PJ > 0 {
		structure = fmt.Sprintf(`(%s("application" "pdf" ("name" "piece.pdf") NIL NIL "base64" %d NIL ("attachment" ("filename" "piece.pdf")) NIL) "mixed" ("boundary" "x") NIL NIL)`, structure, m.PJ)
	}
	return CorpsOutlook{Structure: structure, Parties: map[string]string{"1": texte}}
}

// brutDe : le message entier (en-tetes puis corps). Celui que le dossier
// fournit (partie "" de Corps), sinon un message simple compose de ce que le
// serveur sait du message.
func (d DossierOutlook) brutDe(m Message) string {
	c := d.corpsDe(m)
	if b, ok := c.Parties[""]; ok {
		return b
	}
	return "From: " + m.De + "\r\nTo: " + m.A + "\r\nSubject: " + m.Objet + "\r\nDate: " + m.Date.Format(time.RFC1123Z) +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" + c.Parties["1"]
}

// texteDe : le texte du message, pour la recherche (toutes ses parties, telles
// qu'elles sont servies).
func (d DossierOutlook) texteDe(m Message) string {
	var b strings.Builder
	for _, p := range d.corpsDe(m).Parties {
		b.WriteString(p)
		b.WriteByte('\n')
	}
	return b.String()
}

var sansAccents = strings.NewReplacer("à", "a", "â", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e", "î", "i", "ï", "i",
	"ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ç", "c")

// trouves : UID des messages du dossier dont le texte contient tous les mots,
// sans egard a la casse.
func (o *Outlook) trouves(d DossierOutlook, mots []string) []uint32 {
	forme := func(s string) string {
		s = strings.ToLower(s)
		if o.RechercheSansAccents {
			s = sansAccents.Replace(s)
		}
		return s
	}
	var out []uint32
suivant:
	for _, m := range d.Contenu {
		texte := forme(d.texteDe(m))
		for _, mot := range mots {
			if !strings.Contains(texte, forme(mot)) {
				continue suivant
			}
		}
		out = append(out, m.UID)
	}
	return out
}

// prochainUID attribue un UID au message qui arrive dans le dossier.
func (d *DossierOutlook) prochainUID() uint32 {
	for _, m := range d.Contenu {
		if m.UID >= d.suivant {
			d.suivant = m.UID + 1
		}
	}
	if d.suivant == 0 {
		d.suivant = 1
	}
	u := d.suivant
	d.suivant++
	return u
}

func (d DossierOutlook) nombre() int {
	if len(d.Contenu) > 0 {
		return len(d.Contenu)
	}
	return d.Messages
}

// Commandes : commandes recues (sans etiquette ni jeton), dans l'ordre.
func (o *Outlook) Commandes() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.commandes...)
}

// OublierCommandes vide le journal des commandes recues (entre une ecriture
// voulue et une synchro dont on verifie qu'elle ne fait que lire).
func (o *Outlook) OublierCommandes() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.commandes = nil
}

// Connecter ouvre une session sur le faux serveur (accueil lu).
func (o *Outlook) Connecter(t testing.TB) *imap.Client {
	t.Helper()
	cli, srv := net.Pipe()
	go o.servir(srv)
	c, err := imap.SurConnexion(cli)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Fermer() })
	return c
}

var (
	reAuth           = regexp.MustCompile(`^AUTHENTICATE XOAUTH2(?: (\S+))?$`)
	rePlain          = regexp.MustCompile(`^AUTHENTICATE PLAIN(?: (\S+))?$`)
	reLoginMdp       = regexp.MustCompile(`^LOGIN "((?:[^"\\]|\\.)*)" "((?:[^"\\]|\\.)*)"$`)
	reLoginLitt      = regexp.MustCompile(`^LOGIN \{(\d+)\}$`)
	reRechercheGmail = regexp.MustCompile(`^UID SEARCH X-GM-RAW "(.*)"$`)
	reStatus         = regexp.MustCompile(`^STATUS "(.*)" \(MESSAGES\)$`)
	reExamine        = regexp.MustCompile(`^EXAMINE "(.*?)"( \(CONDSTORE\))?$`)
	reSelect         = regexp.MustCompile(`^SELECT "(.*)"$`)
	// Verification avant ecriture, et commandes qui modifient la boite.
	reEmpreintes = regexp.MustCompile(`^UID FETCH (\S+) \(UID RFC822\.SIZE INTERNALDATE\)$`)
	reMove       = regexp.MustCompile(`^UID MOVE (\S+) "(.*)"$`)
	reStore      = regexp.MustCompile(`^UID STORE (\S+) \+FLAGS\.SILENT \(\\Deleted\)$`)
	reExpunge    = regexp.MustCompile(`^UID EXPUNGE (\S+)$`)
	// Apercu d'un message : sa structure, puis le debut d'une de ses parties
	// (BODY.PEEK seulement : BODY[...] marquerait le message comme lu).
	reStructure = regexp.MustCompile(`^UID FETCH (\d+) \(UID BODYSTRUCTURE\)$`)
	reDebut     = regexp.MustCompile(`^UID FETCH (\d+) \(UID BODY\.PEEK\[([0-9.]*)\]<0\.(\d+)>\)$`)
	// En-tetes de desinscription d'un message.
	reEntetesListe = regexp.MustCompile(`^UID FETCH (\d+) \(UID BODY\.PEEK\[HEADER\.FIELDS \(LIST-UNSUBSCRIBE LIST-UNSUBSCRIBE-POST\)\]\)$`)
	// Recherche dans le texte : mots entre guillemets, ou en litteraux apres
	// CHARSET UTF-8.
	reCorps    = regexp.MustCompile(`BODY "((?:[^"\\]|\\.)*)"`)
	reLitteral = regexp.MustCompile(`\{(\d+)\}$`)
	// FETCH de messages, avec ou sans BODYSTRUCTURE (groupe 2).
	reFetchStandard = regexp.MustCompile(`^UID FETCH (\S+) \(UID RFC822\.SIZE INTERNALDATE FLAGS (?:X-GM-MSGID X-GM-THRID X-GM-LABELS )?(BODYSTRUCTURE )?BODY\.PEEK\[HEADER\.FIELDS \(FROM SUBJECT TO CC\)\]\)$`)
)

// fetchOutlook rend un message comme Exchange : date au jour sur deux
// chiffres, en-tetes en litteral, structure avec piece jointe si PJ > 0.
func fetchOutlook(seq int, m Message, structure, gmail bool) string {
	entetes := "From: " + m.De + "\r\nSubject: " + m.Objet + "\r\n"
	if m.A != "" {
		entetes += "To: " + m.A + "\r\n"
	}
	entetes += "\r\n"
	corps := ""
	if structure {
		texte := `("text" "plain" ("charset" "utf-8") NIL NIL "7bit" 10 1 NIL NIL NIL)`
		corps = "BODYSTRUCTURE " + texte + " "
		if m.PJ > 0 {
			corps = fmt.Sprintf(`BODYSTRUCTURE (%s("application" "pdf" ("name" "piece.pdf") NIL NIL "base64" %d NIL ("attachment" ("filename" "piece.pdf")) NIL) "mixed" ("boundary" "x") NIL NIL) `, texte, m.PJ)
		}
	}
	if gmail {
		corps = fmt.Sprintf("X-GM-MSGID %d X-GM-THRID %d X-GM-LABELS (%s) ", m.GmMsgID, m.GmMsgID, libelles(m)) + corps
	}
	return fmt.Sprintf("* %d FETCH (UID %d RFC822.SIZE %d INTERNALDATE \"%s\" FLAGS (%s) %sBODY[HEADER.FIELDS (FROM SUBJECT TO CC)] {%d}\r\n%s)\r\n",
		seq, m.UID, m.Taille, m.Date.Format("02-Jan-2006 15:04:05 -0700"), drapeaux(m), corps, len(entetes), entetes)
}

func (o *Outlook) capacites() string {
	c := "IMAP4 IMAP4rev1"
	switch {
	case o.MotDePasse == "":
		c += " AUTH=PLAIN"
		if !o.SansXOAUTH2 {
			c += " AUTH=XOAUTH2"
		}
	case !o.SansPlain:
		c += " AUTH=PLAIN"
	}
	if o.LoginInterdit {
		c += " LOGINDISABLED"
	}
	if !o.SansSASLIR {
		c += " SASL-IR"
	}
	if o.Gmail {
		c += " X-GM-EXT-1"
	}
	if o.Capacites != "" {
		return c + " " + o.Capacites
	}
	return c + " UIDPLUS MOVE ID UNSELECT CHILDREN IDLE NAMESPACE LITERAL+"
}

// motDePasseValide compare un identifiant et un mot de passe recus a ceux de
// la boite generique, et note le mot de passe recu.
func (o *Outlook) motDePasseValide(identifiant, motDePasse string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.recus = append(o.recus, motDePasse)
	attendu := o.Identifiant
	if attendu == "" {
		attendu = o.Adresse
	}
	return o.MotDePasse != "" && motDePasse == o.MotDePasse && (attendu == "" || identifiant == attendu)
}

// plainValide decode une reponse SASL PLAIN (« \0identifiant\0mot de passe »).
func (o *Outlook) plainValide(reponse string) bool {
	brut, err := base64.StdEncoding.DecodeString(reponse)
	if err != nil {
		return false
	}
	champs := strings.Split(string(brut), "\x00")
	if len(champs) != 3 || champs[0] != "" {
		return false
	}
	return o.motDePasseValide(champs[1], champs[2])
}

func (o *Outlook) dossier(nom string) (DossierOutlook, bool) {
	for _, d := range o.Dossiers {
		if d.Nom == nom {
			return d, true
		}
	}
	return DossierOutlook{}, false
}

// jetonValide decode une reponse SASL XOAUTH2 et la compare a l'attendu.
func (o *Outlook) jetonValide(reponse string) bool {
	brut, err := base64.StdEncoding.DecodeString(reponse)
	if err != nil {
		return false
	}
	champs := strings.Split(string(brut), "\x01")
	if len(champs) != 4 || champs[2] != "" || champs[3] != "" {
		return false
	}
	adresse, okA := strings.CutPrefix(champs[0], "user=")
	jeton, okJ := strings.CutPrefix(champs[1], "auth=Bearer ")
	if !okA || !okJ || adresse == "" || jeton == "" {
		return false
	}
	return (o.Adresse == "" || adresse == o.Adresse) && (o.Jeton == "" || jeton == o.Jeton)
}

func (o *Outlook) servir(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)
	ecrire := func(s string) { w.WriteString(s); w.Flush() }
	lire := func() (string, bool) {
		l, err := r.ReadString('\n')
		return strings.TrimRight(l, "\r\n"), err == nil
	}
	noter := func(cmd string) {
		o.mu.Lock()
		o.commandes = append(o.commandes, cmd)
		o.mu.Unlock()
	}
	o.mu.Lock()
	o.sessions++
	o.mu.Unlock()
	if o.Accueil != "" {
		ecrire("* OK " + o.Accueil + "\r\n")
	} else {
		ecrire("* OK The Microsoft Exchange IMAP4 service is ready.\r\n")
	}
	generique := o.MotDePasse != ""
	sep := o.Separateur
	if sep == "" {
		sep = "/"
	}
	authentifie := false
	courant := ""     // dossier ouvert par EXAMINE ou SELECT
	ecriture := false // ouvert par SELECT
	cassee := false
	for {
		ligne, ok := lire()
		if !ok {
			return
		}
		tag, cmd, _ := strings.Cut(ligne, " ")
		succes := tag + " OK completed.\r\n"
		if cassee && verbe(cmd) != "LOGOUT" {
			noter(cmd)
			ecrire(tag + " BAD User is authenticated but not connected.\r\n")
			continue
		}
		switch v := verbe(cmd); {
		case v == "CAPABILITY":
			noter(cmd)
			ecrire("* CAPABILITY " + o.capacites() + "\r\n" + succes)
		case v == "AUTHENTICATE" && generique:
			// Boite generique : PLAIN seulement, jamais XOAUTH2.
			noter("AUTHENTICATE PLAIN")
			m := rePlain.FindStringSubmatch(cmd)
			if m == nil || o.SansPlain {
				ecrire(tag + " BAD Unsupported authentication mechanism.\r\n")
				continue
			}
			reponse := m[1]
			if reponse == "" {
				ecrire("+ \r\n")
				if reponse, ok = lire(); !ok {
					return
				}
			} else if o.SansSASLIR {
				ecrire(tag + " BAD reponse initiale sans SASL-IR\r\n")
				continue
			}
			if !o.plainValide(reponse) {
				// Un serveur defaillant pourrait recopier la reponse SASL.
				ecrire(tag + " NO [AUTHENTICATIONFAILED] Authentication failed. " + reponse + "\r\n")
				continue
			}
			authentifie = true
			ecrire(tag + " OK Logged in\r\n")
		case v == "LOGIN" && generique:
			noter("LOGIN")
			if o.LoginInterdit {
				ecrire(tag + " BAD LOGIN is disabled.\r\n")
				continue
			}
			identifiant, motDePasse := "", ""
			if m := reLoginMdp.FindStringSubmatch(cmd); m != nil {
				// Entre guillemets : de l'ASCII seulement, comme l'exige un
				// serveur strict.
				if strings.IndexFunc(cmd, func(r rune) bool { return r > 0x7e }) >= 0 {
					ecrire(tag + " BAD 8-bit data in quoted string.\r\n")
					continue
				}
				dec := strings.NewReplacer(`\"`, `"`, `\\`, `\`)
				identifiant, motDePasse = dec.Replace(m[1]), dec.Replace(m[2])
			} else if m := reLoginLitt.FindStringSubmatch(cmd); m != nil {
				// Litteraux : l'identifiant, puis le mot de passe, chacun
				// apres une invite.
				noter("LOGIN (litteraux)")
				n, _ := strconv.Atoi(m[1])
				ecrire("+ Ready\r\n")
				suite, ok := lire()
				g := reLitteral.FindStringSubmatch(suite)
				if !ok || len(suite) < n || g == nil {
					return
				}
				identifiant = suite[:n]
				ecrire("+ Ready\r\n")
				if motDePasse, ok = lire(); !ok {
					return
				}
				if l, _ := strconv.Atoi(g[1]); l != len(motDePasse) {
					ecrire(tag + " BAD litteral de mauvaise longueur\r\n")
					continue
				}
			} else {
				ecrire(tag + " BAD Error in IMAP command LOGIN.\r\n")
				continue
			}
			if !o.motDePasseValide(identifiant, motDePasse) {
				// Un serveur defaillant pourrait recopier le mot de passe.
				ecrire(tag + " NO [AUTHENTICATIONFAILED] Authentication failed for " + motDePasse + "\r\n")
				continue
			}
			authentifie = true
			ecrire(tag + " OK Logged in\r\n")
		case v == "AUTHENTICATE":
			noter("AUTHENTICATE XOAUTH2")
			m := reAuth.FindStringSubmatch(cmd)
			if m == nil || o.SansXOAUTH2 {
				ecrire(tag + " BAD Command Argument Error. 12\r\n")
				continue
			}
			reponse := m[1]
			if reponse == "" {
				ecrire("+ \r\n")
				if reponse, ok = lire(); !ok {
					return
				}
			} else if o.SansSASLIR {
				ecrire(tag + " BAD reponse initiale sans SASL-IR\r\n")
				continue
			}
			if !o.jetonValide(reponse) {
				if o.DefiErreur {
					ecrire("+ " + base64.StdEncoding.EncodeToString([]byte(`{"status":"400","schemes":"Bearer","scope":"https://outlook.office.com/"}`)) + "\r\n")
					if l, ok := lire(); !ok || l != "" {
						return
					}
				}
				// Un serveur defaillant pourrait recopier la reponse SASL.
				ecrire(tag + " NO AUTHENTICATE failed. " + reponse + "\r\n")
				continue
			}
			authentifie = true
			ecrire(tag + " OK AUTHENTICATE completed.\r\n")
		case v == "LOGIN":
			noter("LOGIN")
			ecrire(tag + " NO LOGIN failed.\r\n")
		case v == "LOGOUT":
			noter(cmd)
			ecrire("* BYE Microsoft Exchange Server IMAP4 server signing off.\r\n" + tag + " OK LOGOUT completed.\r\n")
			return
		case !authentifie:
			noter(cmd)
			ecrire(tag + " BAD User is not authenticated.\r\n")
		case v == "LIST":
			noter(cmd)
			var s strings.Builder
			for _, d := range o.Dossiers {
				fmt.Fprintf(&s, "* LIST (%s) \"%s\" %s\r\n", d.Attributs, sep, nomListe(d.Nom))
			}
			ecrire(s.String() + succes)
		case reStatus.MatchString(cmd):
			noter(cmd)
			o.mu.Lock()
			d, ok := o.dossier(reStatus.FindStringSubmatch(cmd)[1])
			o.mu.Unlock()
			if !ok || d.RefusStatus {
				ecrire(tag + " NO STATUS failed.\r\n")
				continue
			}
			ecrire(fmt.Sprintf("* STATUS %s (MESSAGES %d) \r\n%s", nomListe(d.Nom), d.nombre(), succes))
		case reExamine.MatchString(cmd):
			noter(cmd)
			o.mu.Lock()
			d, ok := o.dossier(reExamine.FindStringSubmatch(cmd)[1])
			o.mu.Unlock()
			if !ok {
				courant = ""
				ecrire(tag + " NO EXAMINE failed.\r\n")
				continue
			}
			courant, ecriture = d.Nom, false
			modseq := ""
			if reExamine.FindStringSubmatch(cmd)[2] != "" {
				modseq = "* OK [HIGHESTMODSEQ 1] Highest\r\n"
			}
			ecrire(fmt.Sprintf("* %d EXISTS\r\n* 0 RECENT\r\n* OK [UIDVALIDITY %d] UIDVALIDITY value\r\n%s%s OK [READ-ONLY] EXAMINE completed.\r\n",
				d.nombre(), d.UIDValidity, modseq, tag))
		case reSelect.MatchString(cmd):
			noter(cmd)
			o.mu.Lock()
			d, ok := o.dossier(reSelect.FindStringSubmatch(cmd)[1])
			o.mu.Unlock()
			if !ok || d.RefusSelect {
				courant = ""
				ecrire(tag + " NO SELECT failed.\r\n")
				continue
			}
			courant, ecriture = d.Nom, true
			ecrire(fmt.Sprintf("* %d EXISTS\r\n* 0 RECENT\r\n* OK [UIDVALIDITY %d] UIDVALIDITY value\r\n%s OK [READ-WRITE] SELECT completed.\r\n",
				d.nombre(), d.UIDValidity, tag))
		case reEmpreintes.MatchString(cmd), reMove.MatchString(cmd), reStore.MatchString(cmd), reExpunge.MatchString(cmd):
			noter(cmd)
			o.mu.Lock()
			rep := o.ecrire(tag, cmd, courant, ecriture)
			o.mu.Unlock()
			ecrire(rep)
		case reRechercheGmail.MatchString(cmd), reGmMsgIDs.MatchString(cmd), reChercherGm.MatchString(cmd):
			noter(cmd)
			o.mu.Lock()
			rep, ok := o.repondreGmail(cmd, courant)
			o.mu.Unlock()
			if !ok {
				ecrire(tag + " BAD Command Error. 12\r\n")
				continue
			}
			ecrire(rep + tag + " OK Success\r\n")
		case cmd == "UID SEARCH ALL", cmd == "UID FETCH 1:* (UID FLAGS)", reFetchStandard.MatchString(cmd), reStructure.MatchString(cmd), reDebut.MatchString(cmd), reEntetesListe.MatchString(cmd):
			noter(cmd)
			o.mu.Lock()
			d, ok := o.dossier(courant)
			rep, suite := "", suiteNormale
			if ok {
				rep, suite = o.lire(tag, cmd, d)
			}
			lenteur := o.Lenteur
			o.mu.Unlock()
			if !ok {
				ecrire(tag + " BAD Command received in Invalid state.\r\n")
				continue
			}
			switch suite {
			case suiteCoupure:
				return
			case suiteSessionPerdue:
				cassee = true
				ecrire(tag + " BAD User is authenticated but not connected.\r\n")
				continue
			}
			if lenteur > 0 && (reFetchStandard.MatchString(cmd) || reStructure.MatchString(cmd)) {
				time.Sleep(lenteur)
			}
			ecrire(rep)
		case strings.HasPrefix(cmd, "UID SEARCH BODY "), strings.HasPrefix(cmd, "UID SEARCH CHARSET "):
			var mots []string
			if strings.HasPrefix(cmd, "UID SEARCH CHARSET ") {
				o.mu.Lock()
				accepte := o.RechercheUTF8
				o.mu.Unlock()
				if !accepte || !strings.HasPrefix(cmd, "UID SEARCH CHARSET UTF-8 BODY {") {
					noter(cmd)
					ecrire(tag + " NO [BADCHARSET (US-ASCII)] The specified charset is not supported.\r\n")
					continue
				}
				// Un litteral par mot : le serveur invite a envoyer la suite.
				reste := cmd
				for {
					g := reLitteral.FindStringSubmatch(reste)
					if g == nil {
						break
					}
					n, _ := strconv.Atoi(g[1])
					ecrire("+ Ready for additional command text.\r\n")
					suite, ok := lire()
					if !ok || len(suite) < n {
						return
					}
					mots = append(mots, suite[:n])
					reste = suite[n:]
				}
				noter("UID SEARCH CHARSET UTF-8 BODY " + strings.Join(mots, " BODY "))
			} else {
				noter(cmd)
				for _, g := range reCorps.FindAllStringSubmatch(cmd, -1) {
					mots = append(mots, strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(g[1]))
				}
			}
			o.mu.Lock()
			d, ok := o.dossier(courant)
			rep := ""
			switch {
			case !ok:
				rep = tag + " BAD Command received in Invalid state.\r\n"
			case o.Limites > 0:
				o.Limites--
				rep = tag + " NO Request is throttled. Suggested Backoff Time: 1500 milliseconds\r\n"
			case d.RefusRecherche || len(mots) == 0:
				rep = tag + " NO SEARCH failed.\r\n"
			default:
				rep = "* SEARCH"
				for _, u := range o.trouves(d, mots) {
					rep += " " + strconv.FormatUint(uint64(u), 10)
				}
				rep += "\r\n" + succes
			}
			lenteur := o.Lenteur
			o.mu.Unlock()
			if lenteur > 0 {
				time.Sleep(lenteur)
			}
			ecrire(rep)
		default:
			noter(cmd)
			ecrire(tag + " BAD Command Error. 12\r\n")
		}
	}
}

// Suites d'une commande de lecture.
const (
	suiteNormale = iota
	suiteCoupure
	suiteSessionPerdue
)

// lire repond a une commande de lecture du dossier ouvert (sous verrou).
func (o *Outlook) lire(tag, cmd string, d DossierOutlook) (string, int) {
	succes := tag + " OK completed.\r\n"
	var s strings.Builder
	switch {
	case cmd == "UID SEARCH ALL":
		if o.CoupureInventaire {
			return "", suiteCoupure
		}
		s.WriteString("* SEARCH")
		for _, m := range d.Contenu {
			s.WriteString(" " + strconv.FormatUint(uint64(m.UID), 10))
		}
		s.WriteString("\r\n")
	case cmd == "UID FETCH 1:* (UID FLAGS)":
		for i, m := range d.Contenu {
			fmt.Fprintf(&s, "* %d FETCH (UID %d FLAGS (%s))\r\n", i+1, m.UID, drapeaux(m))
		}
	case reEntetesListe.MatchString(cmd):
		g := reEntetesListe.FindStringSubmatch(cmd)
		uid, _ := strconv.ParseUint(g[1], 10, 32)
		if d.Illisibles[uint32(uid)] {
			return tag + " NO [SERVERBUG] FETCH Server error - Please try again later.\r\n", suiteNormale
		}
		if o.Limites > 0 {
			o.Limites--
			return tag + " NO Request is throttled. Suggested Backoff Time: 1500 milliseconds\r\n", suiteNormale
		}
		for i, m := range d.Contenu {
			if m.UID != uint32(uid) {
				continue
			}
			entetes := ""
			if m.Desabonnement != "" {
				entetes += "List-Unsubscribe: " + m.Desabonnement + "\r\n"
			}
			if m.UnClic {
				entetes += "List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n"
			}
			entetes += "\r\n"
			fmt.Fprintf(&s, "* %d FETCH (UID %d BODY[HEADER.FIELDS (LIST-UNSUBSCRIBE LIST-UNSUBSCRIBE-POST)] {%d}\r\n%s)\r\n", i+1, m.UID, len(entetes), entetes)
		}
	case reStructure.MatchString(cmd), reDebut.MatchString(cmd):
		g := reStructure.FindStringSubmatch(cmd)
		structure := g != nil
		if !structure {
			g = reDebut.FindStringSubmatch(cmd)
		}
		uid, _ := strconv.ParseUint(g[1], 10, 32)
		if d.Illisibles[uint32(uid)] || structure && d.SansStructure[uint32(uid)] {
			return tag + " NO [SERVERBUG] FETCH Server error - Please try again later.\r\n", suiteNormale
		}
		for i, m := range d.Contenu {
			if m.UID != uint32(uid) {
				continue
			}
			c := d.corpsDe(m)
			if structure {
				fmt.Fprintf(&s, "* %d FETCH (UID %d BODYSTRUCTURE %s)\r\n", i+1, m.UID, c.Structure)
				break
			}
			contenu := c.Parties[g[2]]
			if g[2] == "" {
				contenu = d.brutDe(m)
			}
			if n, _ := strconv.Atoi(g[3]); n < len(contenu) {
				contenu = contenu[:n]
			}
			// Comme Exchange : le contenu avant l'UID.
			fmt.Fprintf(&s, "* %d FETCH (BODY[%s]<0> {%d}\r\n%s UID %d)\r\n", i+1, g[2], len(contenu), contenu, m.UID)
		}
	default:
		o.fetchs++
		if o.CoupureToujours || o.CoupureFetch > 0 && o.fetchs == o.CoupureFetch {
			return "", suiteCoupure
		}
		if o.PerteSession > 0 && o.fetchs == o.PerteSession {
			return "", suiteSessionPerdue
		}
		if o.Limites > 0 {
			o.Limites--
			return tag + " NO Request is throttled. Suggested Backoff Time: 1500 milliseconds\r\n", suiteNormale
		}
		g := reFetchStandard.FindStringSubmatch(cmd)
		voulus, structure := ensemble(g[1]), g[2] != ""
		for _, m := range d.Contenu {
			if voulus(m.UID) && d.Fatals[m.UID] {
				return "", suiteCoupure
			}
		}
		for _, m := range d.Contenu {
			if voulus(m.UID) && (d.Illisibles[m.UID] || structure && d.SansStructure[m.UID]) {
				return tag + " NO [SERVERBUG] FETCH Server error - Please try again later.\r\n", suiteNormale
			}
		}
		for i, m := range d.Contenu {
			if voulus(m.UID) && d.Malformes[m.UID] {
				fmt.Fprintf(&s, "* %d FETCH (UID %d RFC822.SIZE %d BODYSTRUCTURE ((\"text\" \"plain\"\r\n", i+1, m.UID, m.Taille)
			} else if voulus(m.UID) {
				s.WriteString(fetchOutlook(i+1, m, structure, o.Gmail && strings.Contains(cmd, "X-GM-MSGID")))
			}
		}
	}
	return s.String() + succes, suiteNormale
}

// repondreGmail : reponse aux commandes propres a Gmail (X-GM-EXT-1), sous
// verrou. Recherche par categorie ; identifiants Gmail des messages du dossier
// ouvert et recherche par identifiant, qu'emploie la mise a la corbeille de
// Gmail. Faux si le serveur ne joue pas une boite Gmail, ou sans dossier
// ouvert.
func (o *Outlook) repondreGmail(cmd, courant string) (string, bool) {
	if !o.Gmail {
		return "", false
	}
	liste := func(uids []uint32) string {
		rep := "* SEARCH"
		for _, u := range uids {
			rep += " " + strconv.FormatUint(uint64(u), 10)
		}
		return rep + "\r\n"
	}
	if g := reRechercheGmail.FindStringSubmatch(cmd); g != nil {
		return liste(o.Categories[g[1]]), true
	}
	d, ok := o.dossier(courant)
	if !ok {
		return "", false
	}
	if g := reGmMsgIDs.FindStringSubmatch(cmd); g != nil {
		voulus := ensemble(g[1])
		var s strings.Builder
		for i, m := range d.Contenu {
			if voulus(m.UID) {
				fmt.Fprintf(&s, "* %d FETCH (UID %d X-GM-MSGID %d)\r\n", i+1, m.UID, m.GmMsgID)
			}
		}
		return s.String(), true
	}
	gm, _ := strconv.ParseUint(reChercherGm.FindStringSubmatch(cmd)[1], 10, 64)
	var uids []uint32
	for _, m := range d.Contenu {
		if m.GmMsgID == gm {
			uids = append(uids, m.UID)
		}
	}
	return liste(uids), true
}

// ecrire repond a la verification d'avant ecriture et aux commandes qui
// modifient la boite (sous verrou). Ces dernieres exigent un dossier ouvert
// par SELECT.
func (o *Outlook) ecrire(tag, cmd, courant string, ecriture bool) string {
	d := o.Dossier(courant)
	if d == nil {
		return tag + " BAD Command received in Invalid state.\r\n"
	}
	succes := tag + " OK completed.\r\n"
	var s strings.Builder
	if g := reEmpreintes.FindStringSubmatch(cmd); g != nil {
		voulus := ensemble(g[1])
		for i, m := range d.Contenu {
			if voulus(m.UID) {
				fmt.Fprintf(&s, "* %d FETCH (UID %d RFC822.SIZE %d INTERNALDATE \"%s\")\r\n", i+1, m.UID, m.Taille, m.Date.Format("02-Jan-2006 15:04:05 -0700"))
			}
		}
		return s.String() + succes
	}
	if !ecriture {
		return tag + " NO Command received in read-only state.\r\n"
	}
	refuse := func(voulus func(uint32) bool) bool {
		for _, m := range d.Contenu {
			if voulus(m.UID) && d.RefusEcriture[m.UID] {
				return true
			}
		}
		return false
	}
	switch {
	case reMove.MatchString(cmd):
		g := reMove.FindStringSubmatch(cmd)
		voulus := ensemble(g[1])
		vers := o.Dossier(g[2])
		if vers == nil || vers == d {
			return tag + " NO [TRYCREATE] MOVE failed.\r\n"
		}
		if refuse(voulus) {
			return tag + " NO [SERVERBUG] MOVE Server error - Please try again later.\r\n"
		}
		var restent []Message
		var sources, cibles []string
		for _, m := range d.Contenu {
			if !voulus(m.UID) {
				restent = append(restent, m)
				continue
			}
			sources = append(sources, strconv.FormatUint(uint64(m.UID), 10))
			delete(d.marques, m.UID)
			m.UID = vers.prochainUID()
			cibles = append(cibles, strconv.FormatUint(uint64(m.UID), 10))
			vers.Contenu = append(vers.Contenu, m)
		}
		d.Contenu = restent
		if len(sources) > 0 {
			fmt.Fprintf(&s, "* OK [COPYUID %d %s %s] Move completed.\r\n", vers.UIDValidity, strings.Join(sources, ","), strings.Join(cibles, ","))
		}
	case reStore.MatchString(cmd):
		voulus := ensemble(reStore.FindStringSubmatch(cmd)[1])
		if refuse(voulus) {
			return tag + " NO [SERVERBUG] STORE Server error - Please try again later.\r\n"
		}
		if d.marques == nil {
			d.marques = map[uint32]bool{}
		}
		for _, m := range d.Contenu {
			if voulus(m.UID) {
				d.marques[m.UID] = true
			}
		}
	case reExpunge.MatchString(cmd):
		voulus := ensemble(reExpunge.FindStringSubmatch(cmd)[1])
		var restent []Message
		for _, m := range d.Contenu {
			if voulus(m.UID) && d.marques[m.UID] {
				delete(d.marques, m.UID)
				continue
			}
			restent = append(restent, m)
		}
		d.Contenu = restent
	}
	return s.String() + succes
}

// Ecritures : commandes recues qui modifient la boite, dans l'ordre.
func (o *Outlook) Ecritures() []string {
	var out []string
	for _, cmd := range o.Commandes() {
		if reMove.MatchString(cmd) || reStore.MatchString(cmd) || reExpunge.MatchString(cmd) || verbe(cmd) == "EXPUNGE" || verbe(cmd) == "CLOSE" || verbe(cmd) == "DELETE" {
			out = append(out, cmd)
		}
	}
	return out
}

// nomListe : Exchange envoie les noms simples en atomes et cite les autres.
func nomListe(nom string) string {
	if nom != "" && !strings.ContainsAny(nom, " \"\\(){%*") {
		return nom
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(nom) + `"`
}

// VerifierLectureSeule echoue si une commande recue peut modifier la boite.
func (o *Outlook) VerifierLectureSeule(t testing.TB) {
	t.Helper()
	autorises := map[string]bool{"CAPABILITY": true, "AUTHENTICATE": true, "ENABLE": true, "LIST": true,
		"EXAMINE": true, "STATUS": true, "UID SEARCH": true, "UID FETCH": true, "NOOP": true, "LOGOUT": true}
	// LOGIN n'ecrit rien, mais seul un serveur a mot de passe doit en voir.
	o.mu.Lock()
	autorises["LOGIN"] = o.MotDePasse != ""
	o.mu.Unlock()
	for _, cmd := range o.Commandes() {
		if !autorises[verbe(cmd)] {
			t.Errorf("commande hors lecture seule : %q", cmd)
		}
	}
}
