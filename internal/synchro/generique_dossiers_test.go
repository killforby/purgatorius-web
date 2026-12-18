package synchro

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/generique"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/microsoft"
)

const motDePasseTest = "Mot de passe 1 é"

// orangeTest : une boite IMAP generique a la maniere d'Orange. Dossiers
// speciaux sous INBOX, sans attribut special-use ; connexion par mot de
// passe ; un serveur qui annonce CONDSTORE (Outlook ne l'a pas).
func orangeTest() *imaptest.Outlook {
	j := func(annee, jour int) time.Time { return time.Date(annee, 3, jour, 10, 0, 0, 0, time.UTC) }
	return &imaptest.Outlook{
		Adresse: "moi@orange.example", MotDePasse: motDePasseTest,
		Accueil: "IMAP4 server ready", Capacites: "UIDPLUS MOVE NAMESPACE CONDSTORE ENABLE",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "INBOX", Attributs: `\HasChildren`, UIDValidity: 31, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: j(2021, 1), Lu: true, De: "Alice <alice@x.example>", A: "moi@orange.example", Objet: "un"},
				{UID: 2, Taille: 2000, Date: j(2022, 2), De: "promo@y.example", Objet: "deux"},
				{UID: 3, Taille: 30000, Date: j(2023, 3), De: "bob@x.example", Objet: "trois", PJ: 25000},
			}},
			{Nom: "INBOX/OUTBOX", Attributs: `\HasNoChildren`, UIDValidity: 32, Contenu: []imaptest.Message{
				{UID: 4, Taille: 400, Date: j(2024, 6), Lu: true, De: "moi@orange.example", A: "alice@x.example", Objet: "reponse"},
			}},
			{Nom: "INBOX/DRAFT", Attributs: `\HasNoChildren`, UIDValidity: 33},
			{Nom: "INBOX/TRASH", Attributs: `\HasNoChildren`, UIDValidity: 34, Contenu: []imaptest.Message{
				{UID: 7, Taille: 700, Date: j(2024, 7), De: "pub@w.example", Objet: "jete"},
			}},
			{Nom: "INBOX/QUARANTAINE", Attributs: `\HasNoChildren`, UIDValidity: 35, Contenu: []imaptest.Message{
				{UID: 2, Taille: 800, Date: j(2024, 8), De: "loterie@v.example", Objet: "gagne"},
			}},
			{Nom: "Classeur", Attributs: `\Noselect \HasChildren`},
			{Nom: "Classeur/Imp&APQ-ts", Attributs: `\HasNoChildren`, UIDValidity: 36, Contenu: []imaptest.Message{ // « Impôts »
				{UID: 2, Taille: 6000, Date: j(2020, 8), Lu: true, De: "fisc@u.example", Objet: "avis"},
			}},
		},
	}
}

// optionsOrange : session par mot de passe sur le faux serveur, en lecture
// seule, avec le classement des dossiers d'une boite generique. secrets
// compte les lectures du mot de passe.
func optionsOrange(t *testing.T, o *imaptest.Outlook, secrets *int) OptionsDossiers {
	return OptionsDossiers{
		Adresse: "moi@orange.example", Hote: "imap.orange.fr", Lot: 2,
		MotDePasse: func(context.Context) (string, error) {
			if secrets != nil {
				*secrets++
			}
			return motDePasseTest, nil
		},
		Connecter:    func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil },
		Classer:      generique.Classer("imap.orange.fr"),
		LectureSeule: true,
	}
}

// La synchro d'une boite generique : meme moteur que pour Outlook, session
// ouverte par mot de passe. Tous les dossiers sont lus, les roles devines
// rangent les messages (recus, envoyes), et rien n'est modifie dans la boite.
func TestDossiersBoiteGenerique(t *testing.T) {
	c, o := cacheTest(t), orangeTest()
	lectures := 0
	opt := optionsOrange(t, o, &lectures)
	b, err := LancerDossiers(context.Background(), c, opt, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 7 || b.Total != 7 || b.Supprimes != 0 {
		t.Fatalf("bilan : %+v", b)
	}
	o.VerifierLectureSeule(t)
	if lectures != 1 || o.Sessions() != 1 {
		t.Errorf("%d lectures du mot de passe, %d sessions", lectures, o.Sessions())
	}
	if recus := o.MotsDePasseRecus(); len(recus) != 1 || recus[0] != motDePasseTest {
		t.Fatalf("mot de passe recu : %q", recus)
	}
	cmds := o.Commandes()
	if cmds[0] != "CAPABILITY" || cmds[1] != "AUTHENTICATE PLAIN" {
		t.Fatalf("debut de session : %q", cmds[:3])
	}
	for _, cmd := range cmds {
		if strings.Contains(cmd, "XOAUTH2") {
			t.Fatalf("XOAUTH2 tente sur une boite a mot de passe : %q", cmd)
		}
	}
	want := map[string]int{"INBOX": 3, "INBOX/OUTBOX": 1, "INBOX/TRASH": 1, "INBOX/QUARANTAINE": 1, "Classeur/Impôts": 1}
	got := parDossier(t, c)
	if len(got) != len(want) {
		t.Errorf("carte par dossier : %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("dossier %s : %d messages, attendu %d", k, got[k], v)
		}
	}
	if l := lignesDossier(t, c, "INBOX")["un"]; l.Boite != "recu" || l.Expediteur != "alice@x.example" || !l.Lu {
		t.Errorf("message recu : %+v", l)
	}
	if l := lignesDossier(t, c, "INBOX")["trois"]; l.PJ != 25000 {
		t.Errorf("piece jointe : %+v", l)
	}
	// « OUTBOX » est devine comme le dossier des envoyes d'Orange.
	if l := lignesDossier(t, c, "INBOX/OUTBOX")["reponse"]; l.Boite != "envoye" || l.Destinataire != "alice@x.example" {
		t.Errorf("message envoye : %+v", l)
	}
	// Les roles devines sont dans le cache : la liste des dossiers sait ou
	// sont la corbeille et les indesirables.
	dossiers, err := c.ListeDossiers("", "", cache.Mots{})
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]string{}
	for _, d := range dossiers {
		roles[d.Dossier] = d.Role
	}
	for nom, role := range map[string]string{"INBOX": cache.RoleReception, "INBOX/OUTBOX": cache.RoleEnvoyes, "INBOX/DRAFT": cache.RoleBrouillons,
		"INBOX/TRASH": cache.RoleCorbeille, "INBOX/QUARANTAINE": cache.RoleIndesirables, "Classeur/Impôts": ""} {
		if r, ok := roles[nom]; !ok || r != role {
			t.Errorf("role de %s : %q (present : %v), attendu %q", nom, r, ok, role)
		}
	}

	// Seconde synchro : rien a relire ; un message arrive et un autre part.
	o.OublierCommandes()
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("INBOX")
		d.Contenu = append(d.Contenu[1:], imaptest.Message{UID: 9, Taille: 9000, Date: time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC), De: "neuf@x.example", Objet: "neuf"})
	})
	b, err = LancerDossiers(context.Background(), c, opt, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 1 || b.Supprimes != 1 || b.Total != 7 {
		t.Fatalf("seconde synchro : %+v", b)
	}
	if n := len(fetchsMessages(o)); n != 1 {
		t.Errorf("%d lectures de messages a la seconde synchro", n)
	}
	o.VerifierLectureSeule(t)
}

// Options de session incoherentes : refusees avant toute connexion. Un mot de
// passe ne part jamais vers un serveur par defaut.
func TestOptionsDossiersSession(t *testing.T) {
	c, o := cacheTest(t), orangeTest()
	bon := optionsOrange(t, o, nil)
	jeton := func(context.Context) (string, error) { return "jeton", nil }

	sansServeur := bon
	sansServeur.Hote = ""
	if _, err := LancerDossiers(context.Background(), c, sansServeur, nil); !errors.Is(err, ErrSansServeur) {
		t.Errorf("mot de passe sans serveur : %v", err)
	}
	lesDeux := bon
	lesDeux.Jeton = jeton
	if _, err := LancerDossiers(context.Background(), c, lesDeux, nil); err == nil || !strings.Contains(err.Error(), "jeton et mot de passe") {
		t.Errorf("jeton et mot de passe : %v", err)
	}
	aucun := bon
	aucun.MotDePasse = nil
	if _, err := LancerDossiers(context.Background(), c, aucun, nil); err == nil || !strings.Contains(err.Error(), "synchro sans jeton") {
		t.Errorf("ni jeton ni mot de passe : %v", err)
	}
	if o.Sessions() != 0 {
		t.Fatalf("%d connexions ouvertes avec des options refusees", o.Sessions())
	}

	// Un mot de passe illisible (coffre) arrete tout avant la connexion.
	coffre := errors.New("coffre ferme")
	illisible := bon
	illisible.MotDePasse = func(context.Context) (string, error) { return "", coffre }
	if _, err := LancerDossiers(context.Background(), c, illisible, nil); !errors.Is(err, coffre) {
		t.Errorf("mot de passe illisible : %v", err)
	}
	if o.Sessions() != 0 {
		t.Fatalf("connexion ouverte sans mot de passe")
	}

	// L'identifiant, quand il differe de l'adresse.
	o.Identifiant = "prenom.nom"
	if _, err := LancerDossiers(context.Background(), c, bon, nil); !errors.Is(err, imap.ErrAuthentification) {
		t.Errorf("adresse a la place de l'identifiant : %v", err)
	}
	if o.Sessions() != 1 {
		t.Errorf("mot de passe refuse : %d sessions, une seule attendue", o.Sessions())
	}
	avec := bon
	avec.Identifiant = "prenom.nom"
	if b, err := LancerDossiers(context.Background(), c, avec, nil); err != nil || b.Lus != 7 {
		t.Errorf("identifiant : %+v %v", b, err)
	}
}

// Lecture seule : aucune des quatre ecritures n'ouvre de connexion, que la
// boite soit a mot de passe ou a jeton.
func TestEcrituresRefuseesEnLectureSeule(t *testing.T) {
	c, o := cacheTest(t), orangeTest()
	opt := optionsOrange(t, o, nil)
	if _, err := LancerDossiers(context.Background(), c, opt, nil); err != nil {
		t.Fatal(err)
	}
	recus := mustUIDs(t, c, "INBOX")
	if _, err := c.EnvoyerPurgatoire(recus); err != nil {
		t.Fatal(err)
	}
	avant := o.Sessions()
	o.OublierCommandes()
	lectures := 0
	opt = optionsOrange(t, o, &lectures)
	rappel := func(string, int, int) {}
	ctx := context.Background()
	essais := map[string]func() error{
		"corbeille": func() error {
			_, err := MettreALaCorbeilleDossiers(ctx, c, opt, []string{"INBOX"}, 3, rappel)
			return err
		},
		"indesirables": func() error {
			_, err := MettreEnIndesirablesDossiers(ctx, c, opt, recus, 3, rappel)
			return err
		},
		"vidage de la corbeille": func() error {
			_, err := ViderCorbeilleDossiers(ctx, c, opt, 1, rappel)
			return err
		},
		"vidage des indesirables": func() error {
			_, err := ViderIndesirablesDossiers(ctx, c, opt, 1, rappel)
			return err
		},
	}
	for nom, f := range essais {
		if err := f(); !errors.Is(err, ErrLectureSeule) {
			t.Errorf("%s : %v", nom, err)
		}
	}
	if o.Sessions() != avant || len(o.Commandes()) != 0 || lectures != 0 {
		t.Fatalf("ecriture refusee apres %d connexions, %d lectures du mot de passe, commandes %q", o.Sessions()-avant, lectures, o.Commandes())
	}
	// Rien n'a bouge : le Purgatoire garde ses trois messages, la corbeille
	// son message.
	if e, err := c.EtatDuPurgatoire(); err != nil || e.Nombre != 3 {
		t.Errorf("Purgatoire : %+v %v", e, err)
	}
	if got := parDossier(t, c); got["INBOX/TRASH"] != 1 || got["INBOX/QUARANTAINE"] != 1 {
		t.Errorf("le cache a change : %v", got)
	}

	// Meme verrou pour une boite Outlook dont les options le portent.
	ms := outlookTest()
	cm := cacheTest(t)
	if _, _, err := lancerDossiers(t, cm, ms, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	avant = ms.Sessions()
	optMS := OptionsDossiers{Adresse: "moi@outlook.example", LectureSeule: true,
		Jeton: func(context.Context) (string, error) {
			t.Error("jeton demande pour une ecriture refusee")
			return jetonTest, nil
		},
		Connecter: func(context.Context) (*imap.Client, error) { return ms.Connecter(t), nil }}
	if _, err := ViderCorbeilleDossiers(ctx, cm, optMS, 1, rappel); !errors.Is(err, ErrLectureSeule) || ms.Sessions() != avant {
		t.Errorf("boite Outlook en lecture seule : %v, %d connexions", err, ms.Sessions()-avant)
	}
}

// mustUIDs : identifiants (du cache) des messages d'un dossier.
func mustUIDs(t *testing.T, c *cache.Cache, dossier string) []uint32 {
	t.Helper()
	idx, err := c.IndexListe(cache.RequeteListe{Chemin: []cache.Filtre{{Axe: "dossier", Valeur: dossier}}, Tri: "date"})
	if err != nil || len(idx.UIDs) == 0 {
		t.Fatalf("messages de %s : %v %v", dossier, idx.UIDs, err)
	}
	return idx.UIDs
}

// Apercu, recherche dans le texte et lecture des en-tetes de liste passent
// par la meme session a mot de passe, en lecture seule.
func TestLecturesBoiteGenerique(t *testing.T) {
	c, o := cacheTest(t), orangeTest()
	opt := optionsOrange(t, o, nil)
	if _, err := LancerDossiers(context.Background(), c, opt, nil); err != nil {
		t.Fatal(err)
	}
	o.OublierCommandes()
	uids := mustUIDs(t, c, "INBOX/OUTBOX")
	ap, err := ApercuDossiers(context.Background(), c, opt, uids[0])
	if err != nil || !strings.Contains(ap.Texte, "reponse") {
		t.Fatalf("apercu : %+v %v", ap, err)
	}
	b, err := RechercherTexteDossiers(context.Background(), c, opt, "message trois", func(string, int, int) {})
	if err != nil || len(b.UIDs) != 1 {
		t.Fatalf("recherche : %+v %v", b, err)
	}
	if _, err := LireEntetesListe(context.Background(), c, opt, mustUIDs(t, c, "INBOX")); err != nil {
		t.Fatalf("en-tetes de liste : %v", err)
	}
	o.VerifierLectureSeule(t)
	if recus := o.MotsDePasseRecus(); len(recus) != 4 || slices.ContainsFunc(recus, func(s string) bool { return s != motDePasseTest }) {
		t.Fatalf("mots de passe recus : %q", recus)
	}
	for _, cmd := range o.Commandes() {
		if strings.Contains(cmd, "XOAUTH2") {
			t.Fatalf("XOAUTH2 tente : %q", cmd)
		}
	}
}

// capacitesFree : ce que le serveur de Free annonce une fois la session
// ouverte (releve sur une vraie boite).
const capacitesFree = "BINARY CATENATE CHILDREN CONDSTORE CONTEXT=SEARCH ENABLE ESEARCH ESORT I18NLEVEL=1 ID IDLE LIST-EXTENDED LIST-STATUS LITERAL+ LOGIN-REFERRALS MOVE MULTIAPPEND NAMESPACE NOTIFY PREVIEW PREVIEW=FUZZY QRESYNC QUOTA SAVEDATE SEARCHRES SNIPPET=FUZZY SORT SORT=DISPLAY SPECIAL-USE STATUS=SIZE THREAD=ORDEREDSUBJECT THREAD=REFERENCES THREAD=REFS UIDPLUS UNSELECT URL-PARTIAL WITHIN"

// freeTest : une boite IMAP generique a la maniere de Free. Le serveur
// designe lui-meme ses dossiers speciaux (special-use) et sait deplacer et
// supprimer des messages precis. « Spam » n'est qu'un dossier personnel.
func freeTest() *imaptest.Outlook {
	j := func(jour int) time.Time { return time.Date(2025, 4, jour, 9, 0, 0, 0, time.UTC) }
	return &imaptest.Outlook{
		Adresse: "moi@free.example", MotDePasse: motDePasseTest,
		Accueil: "IMAP4 ready", Capacites: capacitesFree,
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Trash", Attributs: `\HasNoChildren \UnMarked \Trash`, UIDValidity: 61, Contenu: []imaptest.Message{
				{UID: 3, Taille: 300, Date: j(3), De: "pub@w.example", Objet: "deja jete"},
			}},
			{Nom: "Junk", Attributs: `\HasNoChildren \UnMarked \Junk`, UIDValidity: 62, Contenu: []imaptest.Message{
				{UID: 4, Taille: 400, Date: j(4), De: "loterie@v.example", Objet: "gagne"},
			}},
			{Nom: "Sent", Attributs: `\HasNoChildren \UnMarked \Sent`, UIDValidity: 63, Contenu: []imaptest.Message{
				{UID: 5, Taille: 500, Date: j(5), Lu: true, De: "moi@free.example", A: "alice@x.example", Objet: "envoye"},
			}},
			{Nom: "Drafts", Attributs: `\HasNoChildren \UnMarked \Drafts`, UIDValidity: 64},
			{Nom: "INBOX", Attributs: `\HasNoChildren`, UIDValidity: 65, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: j(1), De: "alice@x.example", Objet: "un"},
				{UID: 2, Taille: 2000, Date: j(2), De: "promo@y.example", Objet: "deux"},
				{UID: 7, Taille: 7000, Date: j(7), De: "promo@y.example", Objet: "sept"},
			}},
			{Nom: "Spam", Attributs: `\HasNoChildren`, UIDValidity: 66, Contenu: []imaptest.Message{
				{UID: 6, Taille: 600, Date: j(6), De: "vieux@u.example", Objet: "range a la main"},
			}},
		},
	}
}

func optionsFree(t *testing.T, o *imaptest.Outlook) OptionsDossiers {
	return OptionsDossiers{
		Adresse: "moi@free.example", Hote: "imap.free.fr", Lot: 2,
		MotDePasse: func(context.Context) (string, error) { return motDePasseTest, nil },
		Connecter:  func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil },
		Classer:    generique.Classer("imap.free.fr"),
	}
}

func contenuServeur(o *imaptest.Outlook, nom string) []uint32 {
	var uids []uint32
	o.Modifier(func(o *imaptest.Outlook) {
		for _, m := range o.Dossier(nom).Contenu {
			uids = append(uids, m.UID)
		}
	})
	return uids
}

// Les quatre ecritures dans une boite generique dont le serveur designe ses
// dossiers : meme moteur que pour Outlook, session ouverte par mot de passe.
// Les destinations sont les dossiers que le serveur designe (attributs \Trash
// et \Junk) ; un dossier personnel nomme « Spam » n'est qu'un dossier comme
// un autre, dont les messages se deplacent.
func TestEcrituresBoiteGeneriqueDesignee(t *testing.T) {
	c, o := cacheTest(t), freeTest()
	opt := optionsFree(t, o)
	inventaires := 0
	opt.Inventaire = func(dossiers []microsoft.Dossier, capacites []string) {
		inventaires++
		if len(dossiers) != 6 || !slices.Contains(capacites, "MOVE") || !slices.Contains(capacites, "SPECIAL-USE") {
			t.Errorf("inventaire : %d dossiers, capacites %v", len(dossiers), capacites)
		}
		for _, d := range dossiers {
			want := map[string]string{"Trash": cache.RoleCorbeille, "Junk": cache.RoleIndesirables, "Sent": cache.RoleEnvoyes, "Drafts": cache.RoleBrouillons, "INBOX": cache.RoleReception, "Spam": ""}[d.Nom]
			if d.Role != want || d.Devine {
				t.Errorf("inventaire, %s : role %q devine %v", d.Nom, d.Role, d.Devine)
			}
		}
	}
	if b, err := LancerDossiers(context.Background(), c, opt, nil); err != nil || b.Lus != 7 {
		t.Fatalf("synchro : %+v %v", b, err)
	}
	if inventaires != 1 {
		t.Fatalf("%d inventaires pour une passe", inventaires)
	}
	o.VerifierLectureSeule(t)
	ctx := context.Background()
	rappel := func(string, int, int) {}

	// Au Purgatoire : deux messages recus, le message range dans « Spam »,
	// celui de la corbeille.
	recus, spam, jetes := mustUIDs(t, c, "INBOX"), mustUIDs(t, c, "Spam"), mustUIDs(t, c, "Trash")
	if _, err := c.EnvoyerPurgatoire(append(append(append([]uint32{}, recus[:2]...), spam...), jetes...)); err != nil {
		t.Fatal(err)
	}
	o.OublierCommandes()
	b, err := MettreALaCorbeilleDossiers(ctx, c, opt, []string{"INBOX", "Spam", "Trash"}, 3, rappel)
	if err != nil || b.Deplaces != 3 || b.Refuses != 0 {
		t.Fatalf("corbeille : %+v %v", b, err)
	}
	ecrits := o.Ecritures()
	if len(ecrits) != 2 || !strings.HasSuffix(ecrits[0], ` "Trash"`) || !strings.HasPrefix(ecrits[0], "UID MOVE ") || ecrits[1] != `UID MOVE 6 "Trash"` {
		t.Fatalf("ecritures : %q", ecrits)
	}
	if cmds := o.Commandes(); cmds[1] != "AUTHENTICATE PLAIN" || slices.ContainsFunc(cmds, func(s string) bool { return strings.Contains(s, "XOAUTH2") }) {
		t.Fatalf("session d'ecriture : %q", cmds[:3])
	}
	if got := contenuServeur(o, "Trash"); len(got) != 4 {
		t.Fatalf("corbeille du serveur : %v", got)
	}
	if got := contenuServeur(o, "INBOX"); len(got) != 1 || len(contenuServeur(o, "Spam")) != 0 {
		t.Fatalf("boite de reception du serveur : %v", got)
	}

	// Rattrapage, puis le dernier message recu part au courrier indesirable.
	if _, err := LancerDossiers(ctx, c, opt, nil); err != nil {
		t.Fatal(err)
	}
	reste := mustUIDs(t, c, "INBOX")
	o.OublierCommandes()
	b, err = MettreEnIndesirablesDossiers(ctx, c, opt, reste, 1, rappel)
	if err != nil || b.Deplaces != 1 {
		t.Fatalf("indesirables : %+v %v", b, err)
	}
	if ecrits := o.Ecritures(); len(ecrits) != 1 || !strings.HasSuffix(ecrits[0], ` "Junk"`) {
		t.Fatalf("ecritures : %q", ecrits)
	}
	if _, err := LancerDossiers(ctx, c, opt, nil); err != nil {
		t.Fatal(err)
	}

	// Vidages : la corbeille (4 messages), puis les indesirables (2).
	o.OublierCommandes()
	b, err = ViderCorbeilleDossiers(ctx, c, opt, 4, rappel)
	if err != nil || b.Deplaces != 4 {
		t.Fatalf("vidage de la corbeille : %+v %v", b, err)
	}
	if len(contenuServeur(o, "Trash")) != 0 || len(contenuServeur(o, "Junk")) != 2 {
		t.Fatalf("apres le vidage de la corbeille : corbeille %v, indesirables %v", contenuServeur(o, "Trash"), contenuServeur(o, "Junk"))
	}
	for _, e := range o.Ecritures() {
		if !strings.HasPrefix(e, "UID STORE ") && !strings.HasPrefix(e, "UID EXPUNGE ") {
			t.Errorf("ecriture inattendue pendant le vidage : %q", e)
		}
	}
	b, err = ViderIndesirablesDossiers(ctx, c, opt, 2, rappel)
	if err != nil || b.Deplaces != 2 || len(contenuServeur(o, "Junk")) != 0 {
		t.Fatalf("vidage des indesirables : %+v %v, reste %v", b, err, contenuServeur(o, "Junk"))
	}
	if got := contenuServeur(o, "Sent"); len(got) != 1 {
		t.Fatalf("les messages envoyes ont bouge : %v", got)
	}
	if inventaires != 3 {
		t.Errorf("%d inventaires pour trois passes de synchro (les ecritures n'en font pas)", inventaires)
	}
}

// Le serveur a le dernier mot : sans dossier designe (attributs \Trash et
// \Junk), rien n'est ecrit, meme si l'application croyait les ecritures
// ouvertes et meme si des dossiers portent le bon nom.
func TestEcrituresBoiteGeneriqueSansDesignation(t *testing.T) {
	c, o := cacheTest(t), orangeTest()
	opt := optionsOrange(t, o, nil)
	opt.LectureSeule = false
	ctx := context.Background()
	if _, err := LancerDossiers(ctx, c, opt, nil); err != nil {
		t.Fatal(err)
	}
	recus := mustUIDs(t, c, "INBOX")
	if _, err := c.EnvoyerPurgatoire(recus); err != nil {
		t.Fatal(err)
	}
	o.OublierCommandes()
	rappel := func(string, int, int) {}
	if _, err := MettreALaCorbeilleDossiers(ctx, c, opt, []string{"INBOX"}, 3, rappel); !errors.Is(err, ErrCorbeilleAbsente) {
		t.Errorf("corbeille : %v", err)
	}
	if _, err := ViderCorbeilleDossiers(ctx, c, opt, 1, rappel); !errors.Is(err, ErrCorbeilleAbsente) {
		t.Errorf("vidage de la corbeille : %v", err)
	}
	if _, err := MettreEnIndesirablesDossiers(ctx, c, opt, recus, 3, rappel); !errors.Is(err, ErrIndesirablesAbsent) {
		t.Errorf("indesirables : %v", err)
	}
	if _, err := ViderIndesirablesDossiers(ctx, c, opt, 1, rappel); !errors.Is(err, ErrIndesirablesAbsent) {
		t.Errorf("vidage des indesirables : %v", err)
	}
	if e := o.Ecritures(); len(e) != 0 {
		t.Fatalf("ecritures sans dossier designe : %q", e)
	}
	o.VerifierLectureSeule(t)
	if len(contenuServeur(o, "INBOX")) != 3 || len(contenuServeur(o, "INBOX/TRASH")) != 1 || len(contenuServeur(o, "INBOX/QUARANTAINE")) != 1 {
		t.Fatal("la boite a change")
	}

	// Un serveur qui designe ses dossiers mais ne sait ni deplacer ni
	// supprimer precisement : rien non plus.
	c2, f := cacheTest(t), freeTest()
	f.Capacites = "SPECIAL-USE NAMESPACE"
	optF := optionsFree(t, f)
	if _, err := LancerDossiers(ctx, c2, optF, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c2.EnvoyerPurgatoire(mustUIDs(t, c2, "INBOX")); err != nil {
		t.Fatal(err)
	}
	f.OublierCommandes()
	if _, err := MettreALaCorbeilleDossiers(ctx, c2, optF, []string{"INBOX"}, 3, rappel); err == nil || !strings.Contains(err.Error(), "MOVE") {
		t.Errorf("corbeille sans MOVE : %v", err)
	}
	if _, err := ViderCorbeilleDossiers(ctx, c2, optF, 1, rappel); err == nil || !strings.Contains(err.Error(), "UIDPLUS") {
		t.Errorf("vidage sans UIDPLUS : %v", err)
	}
	if e := f.Ecritures(); len(e) != 0 {
		t.Fatalf("ecritures sans MOVE ni UIDPLUS : %q", e)
	}
}

// Une ecriture juge les dossiers avec la regle de classement du compte, celle
// de la synchro : a cote des indesirables que le serveur designe, un dossier
// seulement nomme « Spam » est un dossier ordinaire, dont les messages
// peuvent partir au courrier indesirable.
func TestEcritureBoiteGeneriqueRegleDuCompte(t *testing.T) {
	c, o := cacheTest(t), freeTest()
	opt := optionsFree(t, o)
	ctx := context.Background()
	if _, err := LancerDossiers(ctx, c, opt, nil); err != nil {
		t.Fatal(err)
	}
	spam := mustUIDs(t, c, "Spam")
	o.OublierCommandes()
	b, err := MettreEnIndesirablesDossiers(ctx, c, opt, spam, 1, func(string, int, int) {})
	if err != nil || b.Deplaces != 1 || b.Refuses != 0 {
		t.Fatalf("indesirables : %+v %v", b, err)
	}
	if e := o.Ecritures(); len(e) != 1 || e[0] != `UID MOVE 6 "Junk"` {
		t.Fatalf("ecritures : %q", e)
	}
	if len(contenuServeur(o, "Spam")) != 0 || len(contenuServeur(o, "Junk")) != 2 {
		t.Fatalf("serveur : Spam %v, Junk %v", contenuServeur(o, "Spam"), contenuServeur(o, "Junk"))
	}
}
