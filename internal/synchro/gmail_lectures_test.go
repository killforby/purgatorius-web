package synchro

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/microsoft"
)

// tousGmail : nom du dossier unique de la fausse boite Gmail, tel qu'un compte
// en francais le montre. Le code ne le connait pas : il le retrouve par \All.
const tousGmail = "[Gmail]/Tous les messages"

// gmailTest : fausse boite Gmail. Tout est dans « Tous les messages » ; la
// boite de reception, le spam et la corbeille existent comme chez Gmail, avec
// d'autres numerotations, et ne doivent jamais etre ouverts par les lectures.
func gmailTest() *imaptest.Outlook {
	jour := func(j int) time.Time { return time.Date(2024, 3, j, 10, 0, 0, 0, time.UTC) }
	return &imaptest.Outlook{
		Adresse: "moi@gmail.example", MotDePasse: "abcdefghijklmnop", Gmail: true,
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "INBOX", Attributs: `\HasNoChildren`, UIDValidity: 3, Contenu: []imaptest.Message{
				{UID: 1, GmMsgID: 9002, Taille: 2000, Date: jour(2), De: "Lettre <lettre@y.example>", Objet: "deux"},
			}},
			{Nom: tousGmail, Attributs: `\HasNoChildren \All`, UIDValidity: 7, Contenu: []imaptest.Message{
				{UID: 11, GmMsgID: 9001, Taille: 1000, Date: jour(1), Lu: true, Libelles: []string{`\Inbox`}, De: "Ami <ami@x.example>", A: "moi@gmail.example", Objet: "un"},
				{UID: 12, GmMsgID: 9002, Taille: 2000, Date: jour(2), Libelles: []string{`\Inbox`, "Lettres"}, De: "Lettre <lettre@y.example>", A: "moi@gmail.example", Objet: "deux",
					Desabonnement: "<https://y.example/u?id=2>", UnClic: true},
				{UID: 15, GmMsgID: 9005, Taille: 5000, Date: jour(5), Libelles: []string{`\Inbox`}, De: "Banque <banque@z.example>", A: "moi@gmail.example", Objet: "releve", PJ: 4000},
				{UID: 19, GmMsgID: 9009, Taille: 900, Date: jour(9), Libelles: []string{`\Sent`}, De: "Moi <moi@gmail.example>", A: "ami@x.example", Objet: "reponse"},
			}, Corps: map[uint32]imaptest.CorpsOutlook{}},
			{Nom: "[Gmail]/Spam", Attributs: `\HasNoChildren \Junk`, UIDValidity: 8, Contenu: []imaptest.Message{
				{UID: 11, GmMsgID: 9100, Taille: 700, Date: jour(3), De: "Pub <pub@w.example>", Objet: "facture gagnee"},
			}},
			{Nom: "[Gmail]/Corbeille", Attributs: `\HasNoChildren \Trash`, UIDValidity: 9},
		},
	}
}

// synchroGmail remplit le cache par la synchro de Gmail (Lancer), contre la
// fausse boite.
func synchroGmail(t *testing.T, c *cache.Cache, o *imaptest.Outlook) {
	t.Helper()
	// Mot de passe d'application saisi avec ses espaces, comme Google le montre.
	opt := Options{Adresse: "moi@gmail.example", MotDePasse: "abcd efgh ijkl mnop", Lot: 2,
		Connecter: func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil }}
	b, err := Lancer(context.Background(), c, opt, nil)
	if err != nil {
		t.Fatalf("synchro de la fausse boite Gmail : %v", err)
	}
	if b.Lus != 4 {
		t.Fatalf("synchro de la fausse boite Gmail : %+v", b)
	}
	o.VerifierLectureSeule(t)
}

// optGmail : options de lecture d'une boite Gmail, contre la fausse boite.
func optGmail(t *testing.T, o *imaptest.Outlook) OptionsDossiers {
	return OptionsDossiers{Adresse: "moi@gmail.example", Gmail: true, LectureSeule: true,
		MotDePasse: func(context.Context) (string, error) { return "abcd efgh ijkl mnop", nil },
		Connecter:  func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil }}
}

// sansAutreDossier : les lectures d'une boite Gmail n'ouvrent que « Tous les
// messages », en lecture, et ne marquent rien.
func sansAutreDossier(t *testing.T, o *imaptest.Outlook) string {
	t.Helper()
	o.VerifierLectureSeule(t)
	cmds := strings.Join(o.Commandes(), "|")
	if !strings.Contains(cmds, `EXAMINE "`+tousGmail+`"`) {
		t.Fatalf("« Tous les messages » n'a pas ete ouvert : %q", cmds)
	}
	for _, interdit := range []string{`"INBOX"`, "Spam", "Corbeille", "SELECT", "BODY["} {
		if strings.Contains(cmds, interdit) {
			t.Fatalf("%s dans les commandes : %q", interdit, cmds)
		}
	}
	return cmds
}

func TestGmailSynchroParLaFausseBoite(t *testing.T) {
	c, o := cacheTest(t), gmailTest()
	synchroGmail(t, c, o)
	// Le mot de passe d'application arrive sans ses espaces.
	if recus := o.MotsDePasseRecus(); len(recus) != 1 || recus[0] != "abcdefghijklmnop" {
		t.Fatalf("mots de passe recus : %q", recus)
	}
	tous, ok, err := c.DossierTous()
	if err != nil || !ok || tous.Role != cache.RoleTous || tous.UIDValidity != 7 || tous.Nom != "" {
		t.Fatalf("dossier unique : %+v %v %v", tous, ok, err)
	}
	// Le numero du cache est l'UID de « Tous les messages ».
	e, connu, err := c.EmplacementMessage(15)
	if err != nil || !connu || !e.Tous || e.UIDIMAP != 15 || e.UIDValidity != 7 || e.Dossier != "" {
		t.Fatalf("emplacement : %+v %v %v", e, connu, err)
	}
	if _, connu, err := c.EmplacementMessage(1); err != nil || connu {
		t.Fatalf("message inconnu situe : %v %v", connu, err)
	}
	lots, err := c.CiblesParUIDs([]uint32{12, 15, 15, 4000})
	if err != nil || len(lots) != 1 || lots[0].Dossier.Role != cache.RoleTous || len(lots[0].Cibles) != 2 ||
		lots[0].Cibles[0].UID != 12 || lots[0].Cibles[0].UIDIMAP != 12 || lots[0].Cibles[1].GmMsgID != 9005 || lots[0].Cibles[1].Taille != 5000 {
		t.Fatalf("cibles : %+v %v", lots, err)
	}
	if lots, err := c.CiblesParUIDs([]uint32{4000}); err != nil || len(lots) != 0 {
		t.Fatalf("cibles inconnues : %+v %v", lots, err)
	}
	// Un cache de boite a dossiers, ou jamais synchronise, n'a pas ce dossier.
	if _, ok, err := cacheTest(t).DossierTous(); err != nil || ok {
		t.Fatalf("dossier unique d'un cache vide : %v %v", ok, err)
	}
	d, od := cacheTest(t), outlookTest()
	if _, _, err := lancerDossiers(t, d, od, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := d.DossierTous(); err != nil || ok {
		t.Fatalf("dossier unique d'une boite a dossiers : %v %v", ok, err)
	}
}

func TestGmailApercu(t *testing.T) {
	c, o := cacheTest(t), gmailTest()
	synchroGmail(t, c, o)
	o.OublierCommandes()
	sessions := o.Sessions()
	a, err := ApercuDossiers(context.Background(), c, optGmail(t, o), 15)
	if err != nil || a.Texte == "" || len(a.Pieces) != 1 || a.Pieces[0].Nom != "piece.pdf" {
		t.Fatalf("apercu : %+v %v", a, err)
	}
	if o.Sessions() != sessions+1 {
		t.Fatalf("%d sessions, attendu une", o.Sessions()-sessions)
	}
	cmds := o.Commandes()
	o.VerifierLectureSeule(t)
	tout := strings.Join(cmds, "|")
	if !strings.Contains(tout, `EXAMINE "`+tousGmail+`"`) || strings.Contains(tout, `"INBOX"`) || strings.Contains(tout, "Spam") || strings.Contains(tout, "SELECT") {
		t.Fatalf("commandes : %q", tout)
	}
	if !strings.Contains(tout, "BODY.PEEK[") {
		t.Fatalf("texte lu sans BODY.PEEK : %q", tout)
	}
	// Message inconnu du cache : aucune session.
	if _, err := ApercuDossiers(context.Background(), c, optGmail(t, o), 1); !errors.Is(err, ErrApercuAbsent) || o.Sessions() != sessions+1 {
		t.Fatalf("message inconnu : %v", err)
	}
	// Message parti de la boite depuis la synchro.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier(tousGmail)
		d.Contenu = d.Contenu[:2]
	})
	if _, err := ApercuDossiers(context.Background(), c, optGmail(t, o), 15); !errors.Is(err, ErrApercuAbsent) {
		t.Fatalf("message parti : %v", err)
	}
	// « Tous les messages » renumerote : ses UID ne designent plus les memes
	// messages.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier(tousGmail).UIDValidity = 70 })
	if _, err := ApercuDossiers(context.Background(), c, optGmail(t, o), 12); !errors.Is(err, ErrNumerotation) {
		t.Fatalf("dossier renumerote : %v", err)
	}
	// « Tous les messages » masque en IMAP dans les reglages de Gmail.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier(tousGmail).Attributs = `\HasNoChildren` })
	if _, err := ApercuDossiers(context.Background(), c, optGmail(t, o), 12); !errors.Is(err, ErrTousLesMessagesAbsent) {
		t.Fatalf("dossier \\All absent : %v", err)
	}
	// Mauvais mot de passe d'application.
	mauvais := optGmail(t, o)
	mauvais.MotDePasse = func(context.Context) (string, error) { return "autre", nil }
	if _, err := ApercuDossiers(context.Background(), c, mauvais, 12); !errors.Is(err, imap.ErrAuthentification) {
		t.Fatalf("mauvais mot de passe : %v", err)
	}
}

func TestGmailRechercheDansLeTexte(t *testing.T) {
	c, o := cacheTest(t), gmailTest()
	o.Dossier(tousGmail).Corps = map[uint32]imaptest.CorpsOutlook{
		12: {Parties: map[string]string{"1": "Votre facture de mars est disponible."}},
		19: {Parties: map[string]string{"1": "Merci pour la facture, bien recue."}},
	}
	// Le spam contient le mot aussi : il n'est pas dans « Tous les messages »,
	// et son UID 11 est aussi celui d'un autre message du cache.
	o.Dossier("[Gmail]/Spam").Corps = map[uint32]imaptest.CorpsOutlook{11: {Parties: map[string]string{"1": "facture facture"}}}
	synchroGmail(t, c, o)
	o.OublierCommandes()
	var vus []string
	b, err := RechercherTexteDossiers(context.Background(), c, optGmail(t, o), "Facture", func(dossier string, faits, total int) {
		vus = append(vus, dossier)
	})
	if err != nil || len(b.UIDs) != 2 || b.UIDs[0] != 12 || b.UIDs[1] != 19 || b.Dossiers != 1 || b.Ignores != 0 {
		t.Fatalf("recherche : %+v %v", b, err)
	}
	if len(vus) != 2 || vus[0] != tousGmail || vus[1] != "" {
		t.Fatalf("avancement : %q", vus)
	}
	cmds := o.Commandes()
	o.VerifierLectureSeule(t)
	tout := strings.Join(cmds, "|")
	if !strings.Contains(tout, `EXAMINE "`+tousGmail+`"`) || strings.Contains(tout, `"INBOX"`) || strings.Contains(tout, "Spam") || strings.Contains(tout, "FETCH") {
		t.Fatalf("commandes : %q", tout)
	}
	// Dossier renumerote : saute, rien n'est rendu.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier(tousGmail).UIDValidity = 70 })
	if b, err := RechercherTexteDossiers(context.Background(), c, optGmail(t, o), "facture", nil); err != nil || len(b.UIDs) != 0 || b.Ignores != 1 {
		t.Fatalf("dossier renumerote : %+v %v", b, err)
	}
	// Cache vide : aucune session.
	sessions := o.Sessions()
	if b, err := RechercherTexteDossiers(context.Background(), cacheTest(t), optGmail(t, o), "facture", nil); err != nil || len(b.UIDs) != 0 || o.Sessions() != sessions {
		t.Fatalf("cache vide : %+v %v", b, err)
	}
}

func TestGmailEntetesDeDesinscription(t *testing.T) {
	c, o := cacheTest(t), gmailTest()
	synchroGmail(t, c, o)
	o.OublierCommandes()
	sessions := o.Sessions()
	lus, err := LireEntetesListe(context.Background(), c, optGmail(t, o), []uint32{11, 12, 4000})
	if err != nil || len(lus) != 2 || lus[12].Desinscription != "<https://y.example/u?id=2>" || lus[12].Poste == "" || lus[11] != (imap.EntetesListe{}) {
		t.Fatalf("en-tetes : %+v %v", lus, err)
	}
	if o.Sessions() != sessions+1 {
		t.Fatalf("%d sessions, attendu une", o.Sessions()-sessions)
	}
	sansAutreDossier(t, o)
	// Aucun message connu : pas de session.
	if lus, err := LireEntetesListe(context.Background(), c, optGmail(t, o), []uint32{4000}); err != nil || len(lus) != 0 || o.Sessions() != sessions+1 {
		t.Fatalf("aucun message : %+v %v", lus, err)
	}
}

func TestGmailMessagesEntiers(t *testing.T) {
	c, o := cacheTest(t), gmailTest()
	synchroGmail(t, c, o)
	// Depuis la synchro, l'UID 12 designe un autre message (date differente).
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier(tousGmail)
		for i := range d.Contenu {
			if d.Contenu[i].UID == 12 {
				d.Contenu[i].Date = d.Contenu[i].Date.Add(time.Hour)
			}
		}
	})
	o.OublierCommandes()
	recus := map[uint32]MessageBrut{}
	err := LireBruts(context.Background(), c, optGmail(t, o), []uint32{11, 12, 15, 4000}, 4500, func(m MessageBrut) error {
		recus[m.UID] = m
		return nil
	})
	if err != nil || len(recus) != 4 {
		t.Fatalf("lecture : %+v %v", recus, err)
	}
	if !strings.Contains(string(recus[11].Brut), "Subject: un") || recus[11].Raison != "" || recus[11].Indesirable {
		t.Fatalf("message lu : %+v", recus[11])
	}
	if recus[12].Raison != BrutDifferent || recus[15].Raison != BrutTropGros || recus[4000].Raison != BrutAbsent || len(recus[12].Brut)+len(recus[15].Brut) != 0 {
		t.Fatalf("messages ecartes : %+v", recus)
	}
	o.VerifierLectureSeule(t)
	tout := strings.Join(o.Commandes(), "|")
	if !strings.Contains(tout, `EXAMINE "`+tousGmail+`"`) || strings.Contains(tout, `"INBOX"`) || strings.Contains(tout, "Spam") || strings.Contains(tout, "SELECT") {
		t.Fatalf("commandes : %q", tout)
	}
}

// Une boite Gmail ne s'ouvre que par son mot de passe d'application, sur le
// serveur de Gmail quand aucun autre n'est donne, et rien ne s'y ecrit.
func TestOptionsGmail(t *testing.T) {
	mdp := func(context.Context) (string, error) { return "x", nil }
	opt := OptionsDossiers{Adresse: "moi@gmail.example", Gmail: true, MotDePasse: mdp}
	if err := opt.preparer("essai"); err != nil || opt.Hote != imap.HoteGmail {
		t.Fatalf("options Gmail : %q %v", opt.Hote, err)
	}
	sans := OptionsDossiers{Adresse: "moi@gmail.example", Gmail: true}
	if err := sans.preparer("essai"); err == nil {
		t.Fatal("boite Gmail sans mot de passe d'application acceptee")
	}
	jeton := OptionsDossiers{Adresse: "moi@gmail.example", Gmail: true, Jeton: mdp}
	if err := jeton.preparer("essai"); err == nil {
		t.Fatal("boite Gmail par jeton acceptee")
	}
	deux := OptionsDossiers{Adresse: "moi@gmail.example", Gmail: true, Jeton: mdp, MotDePasse: mdp}
	if err := deux.preparer("essai"); err == nil {
		t.Fatal("boite Gmail par jeton et mot de passe acceptee")
	}
	// Sans Gmail, un mot de passe ne part toujours pas vers un serveur par
	// defaut.
	generique := OptionsDossiers{Adresse: "moi@x.example", MotDePasse: mdp}
	if err := generique.preparer("essai"); !errors.Is(err, ErrSansServeur) {
		t.Fatalf("mot de passe sans serveur : %v", err)
	}
}

// Rien de ce qui ecrit dossier par dossier, ni la synchro par dossiers, ne
// s'applique a une boite Gmail : refuse avant toute connexion, meme sans
// l'option LectureSeule.
func TestGmailEcrituresParDossierRefusees(t *testing.T) {
	c, o := cacheTest(t), gmailTest()
	synchroGmail(t, c, o)
	sessions := o.Sessions()
	opt := optGmail(t, o)
	opt.LectureSeule = false
	ctx := context.Background()
	if _, err := MettreEnIndesirablesDossiers(ctx, c, opt, []uint32{12}, 1, nil); !errors.Is(err, ErrLectureSeule) {
		t.Fatalf("mise en indesirables : %v", err)
	}
	// Les trois suivantes partent des dossiers du cache : une boite Gmail n'en
	// a pas, elles s'arretent encore plus tot (rien a deplacer ni a vider).
	if _, err := c.EnvoyerPurgatoire([]uint32{12}); err != nil {
		t.Fatal(err)
	}
	if b, err := MettreALaCorbeilleDossiers(ctx, c, opt, nil, 1, nil); err == nil || b.Deplaces != 0 {
		t.Fatalf("corbeille par dossier : %+v %v", b, err)
	}
	if b, err := ViderCorbeilleDossiers(ctx, c, opt, 1, nil); err == nil || b.Deplaces != 0 {
		t.Fatalf("vidage de la corbeille : %+v %v", b, err)
	}
	if b, err := ViderIndesirablesDossiers(ctx, c, opt, 1, nil); err == nil || b.Deplaces != 0 {
		t.Fatalf("vidage des indesirables : %+v %v", b, err)
	}
	// Sans nombre confirme non plus (0 : pas de controle du nombre).
	for nom, f := range map[string]func() (BilanCorbeille, error){
		"corbeille":    func() (BilanCorbeille, error) { return MettreALaCorbeilleDossiers(ctx, c, opt, nil, 0, nil) },
		"vidage":       func() (BilanCorbeille, error) { return ViderCorbeilleDossiers(ctx, c, opt, 0, nil) },
		"indesirables": func() (BilanCorbeille, error) { return ViderIndesirablesDossiers(ctx, c, opt, 0, nil) },
		"deplacement":  func() (BilanCorbeille, error) { return MettreEnIndesirablesDossiers(ctx, c, opt, []uint32{12}, 0, nil) },
	} {
		if b, err := f(); b.Deplaces != 0 || o.Sessions() != sessions {
			t.Fatalf("%s sans nombre confirme : %+v %v (%d sessions)", nom, b, err, o.Sessions()-sessions)
		}
	}
	if _, err := LancerDossiers(ctx, c, opt, nil); err == nil {
		t.Fatal("synchro par dossiers d'une boite Gmail acceptee")
	}
	if o.Sessions() != sessions || len(o.Ecritures()) != 0 {
		t.Fatalf("%d sessions, ecritures %q", o.Sessions()-sessions, o.Ecritures())
	}
	// Le cache est reste celui d'une boite Gmail.
	if d, err := c.Dossiers(); err != nil || len(d) != 0 {
		t.Fatalf("dossiers apparus dans le cache Gmail : %+v %v", d, err)
	}
}

// Le spam et la corbeille d'une boite Gmail ne sont pas dans « Tous les
// messages » : ils se lisent dossier par dossier, comme ceux d'une boite IMAP
// generique, la session ouverte comme celle de la synchro de Gmail (LOGIN,
// mot de passe d'application sans ses espaces).
func TestGmailSpamEtCorbeilleParDossiers(t *testing.T) {
	c, o := cacheTest(t), gmailTest()
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("[Gmail]/Corbeille").Contenu = []imaptest.Message{
			{UID: 4, GmMsgID: 9200, Taille: 1500, Date: time.Date(2024, 3, 4, 10, 0, 0, 0, time.UTC), Lu: true, De: "Ami <ami@x.example>", Objet: "vieux"},
		}
	})
	designes := func(liste []imap.Dossier) []microsoft.Dossier {
		var gardes []imap.Dossier
		for _, d := range liste {
			if r := microsoft.RoleSpecial(d); r == microsoft.RoleIndesirables || r == microsoft.RoleCorbeille {
				gardes = append(gardes, d)
			}
		}
		return microsoft.ClasserAvec(gardes, func(d imap.Dossier, _ map[string]string, _ map[string]bool) (string, bool) {
			return microsoft.RoleSpecial(d), false
		})
	}
	opt := OptionsDossiers{Adresse: "moi@gmail.example", Hote: imap.HoteGmail, MotDePasseGmail: true, LectureSeule: true, Lot: 2, Classer: designes,
		MotDePasse: func(context.Context) (string, error) { return "abcd efgh ijkl mnop", nil },
		Connecter:  func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil }}
	ctx := context.Background()
	b, err := LancerDossiers(ctx, c, opt, nil)
	if err != nil || b.Lus != 2 || b.Total != 2 {
		t.Fatalf("synchro du spam et de la corbeille : %+v %v", b, err)
	}
	o.VerifierLectureSeule(t)
	cmds := strings.Join(o.Commandes(), "|")
	if !strings.Contains(cmds, "LOGIN") || strings.Contains(cmds, "AUTHENTICATE") {
		t.Fatalf("la session ne s'ouvre pas par LOGIN : %q", cmds)
	}
	for _, recu := range o.MotsDePasseRecus() {
		if recu != "abcdefghijklmnop" {
			t.Fatalf("mot de passe recu par le serveur : %q", recu)
		}
	}
	for _, interdit := range []string{`"INBOX"`, "Tous les messages", "SELECT", "X-GM-"} {
		if strings.Contains(cmds, interdit) {
			t.Fatalf("%s dans les commandes : %q", interdit, cmds)
		}
	}
	lignes, err := c.ListeDossiers("", "", cache.Mots{})
	if err != nil || len(lignes) != 2 {
		t.Fatalf("dossiers du cache : %+v %v", lignes, err)
	}
	roles := map[string]string{}
	for _, l := range lignes {
		roles[l.Dossier] = l.Role
		if l.Nombre != 1 {
			t.Fatalf("dossier %s : %+v", l.Dossier, l)
		}
	}
	if roles["[Gmail]/Spam"] != microsoft.RoleIndesirables || roles["[Gmail]/Corbeille"] != microsoft.RoleCorbeille {
		t.Fatalf("roles : %v", roles)
	}
	// Sans l'option, la meme boite s'ouvrirait comme une boite IMAP generique,
	// par AUTHENTICATE PLAIN : ce n'est pas ce que la synchro de Gmail fait.
	o.OublierCommandes()
	opt.MotDePasseGmail = false
	opt.MotDePasse = func(context.Context) (string, error) { return "abcdefghijklmnop", nil }
	if _, err := LancerDossiers(ctx, c, opt, nil); err != nil {
		t.Fatal(err)
	}
	if cmds := strings.Join(o.Commandes(), "|"); !strings.Contains(cmds, "AUTHENTICATE") {
		t.Fatalf("sans l'option : %q", cmds)
	}
	// Rien ne s'ecrit avec ces options.
	sessions := o.Sessions()
	if _, err := ViderCorbeilleDossiers(ctx, c, opt, 1, nil); !errors.Is(err, ErrLectureSeule) {
		t.Fatalf("vidage de la corbeille : %v", err)
	}
	if _, err := ViderIndesirablesDossiers(ctx, c, opt, 1, nil); !errors.Is(err, ErrLectureSeule) {
		t.Fatalf("vidage du spam : %v", err)
	}
	if o.Sessions() != sessions || len(o.Ecritures()) != 0 {
		t.Fatalf("%d sessions, ecritures %q", o.Sessions()-sessions, o.Ecritures())
	}
}
