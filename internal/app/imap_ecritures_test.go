package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/historique"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/synchro"
)

const mdpFree = "Mot de passe Free 1"

// capacitesFree : ce que le serveur de Free annonce une fois la session
// ouverte (releve sur une vraie boite).
const capacitesFree = "BINARY CATENATE CHILDREN CONDSTORE CONTEXT=SEARCH ENABLE ESEARCH ESORT I18NLEVEL=1 ID IDLE LIST-EXTENDED LIST-STATUS LITERAL+ LOGIN-REFERRALS MOVE MULTIAPPEND NAMESPACE NOTIFY PREVIEW PREVIEW=FUZZY QRESYNC QUOTA SAVEDATE SEARCHRES SNIPPET=FUZZY SORT SORT=DISPLAY SPECIAL-USE STATUS=SIZE THREAD=ORDEREDSUBJECT THREAD=REFERENCES THREAD=REFS UIDPLUS UNSELECT URL-PARTIAL WITHIN"

// boiteFree : une boite IMAP generique a la maniere de Free. Le serveur
// designe lui-meme ses dossiers speciaux et sait deplacer et supprimer des
// messages precis : les ecritures y sont possibles.
func boiteFree() *imaptest.Outlook {
	j := func(jour int) time.Time { return time.Date(2025, 4, jour, 9, 0, 0, 0, time.UTC) }
	return &imaptest.Outlook{
		Adresse: "moi@free.example", MotDePasse: mdpFree,
		Accueil: "IMAP4 ready", Capacites: capacitesFree,
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Trash", Attributs: `\HasNoChildren \UnMarked \Trash`, UIDValidity: 71, Contenu: []imaptest.Message{
				{UID: 3, Taille: 300, Date: j(3), De: "pub@w.example", Objet: "deja jete"},
			}},
			{Nom: "Junk", Attributs: `\HasNoChildren \UnMarked \Junk`, UIDValidity: 72, Contenu: []imaptest.Message{
				{UID: 4, Taille: 400, Date: j(4), De: "loterie@v.example", Objet: "gagne"},
			}},
			{Nom: "Sent", Attributs: `\HasNoChildren \UnMarked \Sent`, UIDValidity: 73, Contenu: []imaptest.Message{
				{UID: 5, Taille: 500, Date: j(5), Lu: true, De: "moi@free.example", A: "alice@x.example", Objet: "envoye"},
			}},
			{Nom: "Drafts", Attributs: `\HasNoChildren \UnMarked \Drafts`, UIDValidity: 74},
			{Nom: "INBOX", Attributs: `\HasNoChildren`, UIDValidity: 75, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: j(1), De: "Alice <alice@x.example>", Objet: "un"},
				{UID: 2, Taille: 2000, Date: j(2), De: "Promo <lettre@y.example>", Objet: "deux", Desabonnement: "<https://y.example/stop?u=2>", UnClic: true},
				{UID: 7, Taille: 7000, Date: j(7), De: "Promo <lettre@y.example>", Objet: "sept", Desabonnement: "<https://y.example/stop?u=7>", UnClic: true},
				{UID: 8, Taille: 8000, Date: j(8), De: "Bob <bob@z.example>", Objet: "huit"},
			}},
		},
	}
}

// ajouterFree enregistre le compte de la fausse boite Free.
func ajouterFree(t *testing.T, a *App) CompteVue {
	t.Helper()
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Free", Adresse: "moi@free.example", Fournisseur: comptes.FournisseurIMAP,
		MotDePasse: mdpFree, Hote: "imap.free.fr"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.fermerLecteur(cv.ID) })
	return cv
}

// Les ecritures d'un compte IMAP generique dont le serveur designe ses
// dossiers : fermees tant qu'aucune synchro ne l'a constate, ouvertes
// ensuite. Corbeille, vidages, courrier indesirable, expediteurs bloques,
// desinscription et lettres passent par le meme moteur que pour Outlook, par
// mot de passe, sans rien demander a Microsoft. Le serveur garde le dernier
// mot : s'il ne designe plus sa corbeille, rien n'est ecrit et la synchro
// suivante referme les ecritures.
func TestCompteIMAPEcritures(t *testing.T) {
	registreAPart(t)
	o := boiteFree()
	a, f := appIMAP(t, o)
	attendre, _ := suiviSynchros(t, a)
	cv := ajouterFree(t, a)
	ecritures := func() bool {
		t.Helper()
		reg, err := comptes.Lire()
		if err != nil {
			t.Fatal(err)
		}
		c, _ := reg.Compte(cv.ID)
		return c.Ecritures
	}
	uidsDe := func(objets ...string) []uint32 {
		t.Helper()
		idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille"})
		if err != nil {
			t.Fatal(err)
		}
		lignes, err := a.LignesListe(cv.ID, idx.UIDs)
		if err != nil {
			t.Fatal(err)
		}
		var out []uint32
		for _, obj := range objets {
			trouve := false
			for _, l := range lignes {
				if l.Objet == obj {
					out, trouve = append(out, l.UID), true
				}
			}
			if !trouve {
				t.Fatalf("message %q introuvable", obj)
			}
		}
		return out
	}
	nb := func(nom string) int {
		n := 0
		o.Modifier(func(o *imaptest.Outlook) { n = len(o.Dossier(nom).Contenu) })
		return n
	}

	// Avant toute synchro : lecture seule, rien ne s'ecrit.
	if !cv.LectureSeule || ecritures() {
		t.Fatalf("compte neuf : %+v", cv)
	}
	if r := a.ViderCorbeilleOutlook(cv.ID, 1); r.Code != erreurIMAPLectureSeule || o.Sessions() != 0 {
		t.Fatalf("ecriture avant toute synchro : %+v", r)
	}
	// Le controle de la boite annonce ce que le serveur permet.
	if r := a.VerifierCompteIMAP(cv.ID); !r.OK || !r.Ecritures || !r.CorbeilleDesignee || !r.IndesirablesDesignes {
		t.Fatalf("controle : %+v", r)
	}
	if ecritures() {
		t.Fatal("le controle seul a ouvert les ecritures")
	}

	// La synchro constate que le serveur designe sa corbeille et sait
	// deplacer et supprimer : les ecritures s'ouvrent.
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" || x.Lus != 7 {
		t.Fatalf("synchro : %+v", x)
	}
	if !ecritures() {
		t.Fatal("ecritures non ouvertes apres la synchro")
	}
	if e := a.Etat(); len(e.Comptes) != 1 || e.Comptes[0].LectureSeule || e.Comptes[0].Fournisseur != "imap" {
		t.Fatalf("etat : %+v", e.Comptes)
	}
	o.VerifierLectureSeule(t)

	// 1. Corbeille : deux messages au Purgatoire, la boite de reception
	// cochee.
	if _, err := a.EnvoyerPurgatoire(cv.ID, uidsDe("un", "huit")); err != nil {
		t.Fatal(err)
	}
	ap, err := a.ApercuCorbeilleOutlook(cv.ID)
	if err != nil || len(ap.Lignes) != 1 || ap.Lignes[0].Dossier != "INBOX" || !ap.Lignes[0].Deplacable || ap.CorbeilleNombre != 1 {
		t.Fatalf("apercu de la corbeille : %+v %v", ap, err)
	}
	// La mise a la corbeille de Gmail reste refusee : le mot de passe ne
	// part pas vers Gmail.
	if r := a.MettreALaCorbeille(cv.ID, 2); r.Code == "" || len(o.Ecritures()) != 0 {
		t.Fatalf("corbeille par le chemin Gmail : %+v", r)
	}
	o.OublierCommandes()
	r := a.MettreALaCorbeilleOutlook(cv.ID, []string{"INBOX"}, 2)
	if r.Code != "" || r.Deplaces != 2 || r.Taille != 9000 {
		t.Fatalf("mise a la corbeille : %+v", r)
	}
	if e := o.Ecritures(); len(e) != 1 || !strings.HasPrefix(e[0], "UID MOVE ") || !strings.HasSuffix(e[0], ` "Trash"`) {
		t.Fatalf("ecritures : %q", e)
	}
	if cmds := o.Commandes(); cmds[1] != "AUTHENTICATE PLAIN" {
		t.Fatalf("session d'ecriture : %q", cmds[:3])
	}
	if x := attendre(); x.Code != "" { // synchro de rattrapage, lancee toute seule
		t.Fatalf("synchro apres corbeille : %+v", x)
	}
	if nb("Trash") != 3 || nb("INBOX") != 2 {
		t.Fatalf("serveur apres la corbeille : corbeille %d, reception %d", nb("Trash"), nb("INBOX"))
	}

	// 2. Vider la corbeille : apercu puis suppression definitive.
	av, err := a.ApercuVidageCorbeilleOutlook(cv.ID)
	if err != nil || av.Nombre != 3 || av.Taille != 9300 || len(av.Expediteurs) != 3 {
		t.Fatalf("apercu du vidage de la corbeille : %+v %v", av, err)
	}
	if r := a.ViderCorbeilleOutlook(cv.ID, 2); r.Code != "ecart" || nb("Trash") != 3 {
		t.Fatalf("vidage avec un nombre faux : %+v", r)
	}
	if r := a.ViderCorbeilleOutlook(cv.ID, 3); r.Code != "" || r.Deplaces != 3 || nb("Trash") != 0 {
		t.Fatalf("vidage de la corbeille : %+v, reste %d", r, nb("Trash"))
	}
	attendre()

	// 3. Courrier indesirable : un message y part, puis le dossier est vide.
	if r := a.MettreEnIndesirablesOutlook(cv.ID, uidsDe("deux"), 1); r.Code != "" || r.Deplaces != 1 || nb("Junk") != 2 {
		t.Fatalf("courrier indesirable : %+v, dossier %d", r, nb("Junk"))
	}
	attendre()
	ai, err := a.ApercuVidageIndesirablesOutlook(cv.ID)
	if err != nil || ai.Nombre != 2 {
		t.Fatalf("apercu du vidage des indesirables : %+v %v", ai, err)
	}
	if r := a.ViderIndesirablesOutlook(cv.ID, 2); r.Code != "" || r.Deplaces != 2 || nb("Junk") != 0 {
		t.Fatalf("vidage des indesirables : %+v, reste %d", r, nb("Junk"))
	}
	attendre()

	// 4. Desinscription et lettres : les en-tetes se lisent par la meme
	// session a mot de passe.
	p := a.PreparerDesinscriptionOutlook(cv.ID, uidsDe("sept"))
	if !p.OK || len(p.Lignes) != 1 || p.Lignes[0].Expediteur != "lettre@y.example" || p.Lignes[0].Methode != "clic" {
		t.Fatalf("preparation de la desinscription : %+v", p)
	}
	if an := a.AnalyserLettresOutlook(cv.ID); !an.OK {
		t.Fatalf("analyse des lettres : %+v", an)
	}
	if e, err := a.LettresOutlook(cv.ID); err != nil || len(e.Lignes) != 1 || e.Lignes[0].Adresse != "lettre@y.example" {
		t.Fatalf("lettres : %+v %v", e, err)
	}

	// 5. Expediteur bloque : ses nouveaux messages partent en indesirables
	// apres la synchro.
	if n, err := a.BloquerExpediteursOutlook(cv.ID, []string{"lettre@y.example"}); err != nil || n != 1 {
		t.Fatalf("blocage : %d %v", n, err)
	}
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("INBOX")
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 20, Taille: 2000, Date: time.Now().Add(time.Minute), De: "Promo <lettre@y.example>", Objet: "encore"})
	})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" || x.Lus != 1 {
		t.Fatalf("synchro : %+v", x)
	}
	for limite := time.Now().Add(5 * time.Second); nb("Junk") != 1; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limite) {
			t.Fatalf("le message de l'expediteur bloque n'est pas parti en indesirables (dossier : %d)", nb("Junk"))
		}
	}
	attendre() // synchro de rattrapage apres le deplacement

	// Tout s'est fait par mot de passe, sans rien demander a Microsoft.
	for _, cmd := range o.Commandes() {
		if strings.Contains(cmd, "XOAUTH2") {
			t.Fatalf("XOAUTH2 tente : %q", cmd)
		}
	}
	for _, recu := range o.MotsDePasseRecus() {
		if recu != mdpFree {
			t.Fatalf("mot de passe recu : %q", recu)
		}
	}
	if len(f.recues()) != 0 {
		t.Fatalf("demandes parties chez Microsoft : %v", f.recues())
	}
	// L'historique garde chaque ecriture.
	lignes, err := historique.Lire()
	if err != nil {
		t.Fatal(err)
	}
	vues := map[string]int{}
	for _, l := range lignes {
		if l.Compte != cv.ID {
			t.Fatalf("ligne d'un autre compte : %+v", l)
		}
		vues[l.Action] += l.Nombre
	}
	for action, n := range map[string]int{historique.Corbeille: 2, historique.VidageCorbeille: 3, historique.Indesirables: 1, historique.VidageIndesirables: 2, historique.BlocageDeplace: 1} {
		if vues[action] != n {
			t.Errorf("historique, %s : %d, attendu %d (%v)", action, vues[action], n, vues)
		}
	}

	// 6. Le serveur a le dernier mot. Il ne designe plus sa corbeille : une
	// ecriture demandee avant la synchro suivante n'ecrit rien...
	if _, err := a.EnvoyerPurgatoire(cv.ID, uidsDe("sept")); err != nil {
		t.Fatal(err)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Trash").Attributs = `\HasNoChildren` })
	o.OublierCommandes()
	if r := a.MettreALaCorbeilleOutlook(cv.ID, []string{"INBOX"}, 1); r.Code != erreurIMAPCorbeilleAbsente || r.Deplaces != 0 || len(o.Ecritures()) != 0 {
		t.Fatalf("corbeille que le serveur ne designe plus : %+v, ecritures %q", r, o.Ecritures())
	}
	// ... et la synchro suivante referme les ecritures.
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("synchro : %+v", x)
	}
	if ecritures() || !a.Etat().Comptes[0].LectureSeule {
		t.Fatal("ecritures toujours ouvertes alors que le serveur ne designe plus sa corbeille")
	}
	avant := o.Sessions()
	if r := a.MettreALaCorbeilleOutlook(cv.ID, []string{"INBOX"}, 1); r.Code != erreurIMAPLectureSeule || o.Sessions() != avant {
		t.Fatalf("ecriture une fois les ecritures refermees : %+v", r)
	}
	if _, err := a.BlocagesOutlook(cv.ID); err == nil {
		t.Error("expediteurs bloques lus pour un compte en lecture seule")
	}
	// Les expediteurs deja bloques ne sont plus appliques apres la synchro.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("INBOX")
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 21, Taille: 2100, Date: time.Now().Add(2 * time.Minute), De: "Promo <lettre@y.example>", Objet: "toujours"})
	})
	o.OublierCommandes()
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" || x.Lus != 1 {
		t.Fatalf("synchro : %+v", x)
	}
	time.Sleep(50 * time.Millisecond)
	if len(o.Ecritures()) != 0 {
		t.Fatalf("expediteur bloque applique sur une boite en lecture seule : %q", o.Ecritures())
	}

	// 7. Le serveur designe de nouveau sa corbeille : la synchro rouvre les
	// ecritures. Un autre serveur pour le meme compte les referme aussitot.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Trash").Attributs = `\HasNoChildren \Trash` })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	attendre()
	if !ecritures() {
		t.Fatal("ecritures non rouvertes")
	}
	if _, err := a.AjouterCompte(NouveauCompte{Nom: "Free", Adresse: "moi@free.example", Fournisseur: comptes.FournisseurIMAP, MotDePasse: mdpFree, Hote: "imap.free.fr"}); err != nil {
		t.Fatal(err)
	}
	if !ecritures() {
		t.Fatal("meme serveur : les ecritures ne devaient pas se refermer")
	}
	if _, err := a.AjouterCompte(NouveauCompte{Nom: "Free", Adresse: "moi@free.example", Fournisseur: comptes.FournisseurIMAP, MotDePasse: mdpFree, Hote: "mail.infomaniak.com"}); err != nil {
		t.Fatal(err)
	}
	if ecritures() {
		t.Fatal("autre serveur : les ecritures devaient se refermer")
	}
	// Un autre port du meme serveur est un autre service : meme prudence.
	if _, err := a.AjouterCompte(NouveauCompte{Nom: "Free", Adresse: "moi@free.example", Fournisseur: comptes.FournisseurIMAP, MotDePasse: mdpFree, Hote: "imap.free.fr"}); err != nil {
		t.Fatal(err)
	}
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	attendre()
	if !ecritures() {
		t.Fatal("ecritures non rouvertes apres le retour au serveur d'origine")
	}
	if _, err := a.AjouterCompte(NouveauCompte{Nom: "Free", Adresse: "moi@free.example", Fournisseur: comptes.FournisseurIMAP, MotDePasse: mdpFree, Hote: "imap.free.fr", Port: 1993}); err != nil {
		t.Fatal(err)
	}
	if ecritures() {
		t.Fatal("autre port : les ecritures devaient se refermer")
	}
}

// Le constat de la synchro ne concerne que les boites IMAP generiques : il ne
// marque jamais un compte Outlook ou Gmail, dont les ecritures ne dependent
// pas de ce drapeau.
func TestNoterEcrituresIMAPAutresComptes(t *testing.T) {
	registreAPart(t)
	a := NewApp()
	ids := map[string]string{}
	_, err := comptes.Modifier(func(r *comptes.Registre) error {
		for _, x := range []struct{ adresse, mode string }{
			{"moi@hotmail.example", comptes.ModeOAuthMicrosoft}, {"moi@gmail.example", comptes.ModeMotDePasseApp}, {"moi@free.example", comptes.ModeMotDePasseIMAP},
		} {
			c := comptes.Compte{ID: comptes.ID(x.adresse), Nom: x.mode, Adresse: x.adresse, Mode: x.mode}
			if x.mode == comptes.ModeMotDePasseIMAP {
				c.Hote, c.Port = "imap.free.fr", 993
			}
			r.Comptes = append(r.Comptes, c)
			ids[x.mode] = c.ID
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		a.noterEcrituresIMAP(id, true)
	}
	a.noterEcrituresIMAP("inconnu", true)
	reg, err := comptes.Lire()
	if err != nil {
		t.Fatal(err)
	}
	for mode, id := range ids {
		c, ok := reg.Compte(id)
		if !ok || c.Ecritures != (mode == comptes.ModeMotDePasseIMAP) {
			t.Errorf("%s : ecritures %v", mode, c.Ecritures)
		}
	}
	if len(reg.Comptes) != 3 {
		t.Errorf("%d comptes au registre", len(reg.Comptes))
	}
}

// Les options d'ecriture d'un compte : verrouillees pour une boite IMAP
// generique tant que ses ecritures ne sont pas ouvertes, jamais par jeton
// pour elle, jamais par mot de passe pour Outlook.
func TestOptionsEcriture(t *testing.T) {
	a := NewApp()
	a.connecterIMAP = func(context.Context) (*imap.Client, error) { return nil, context.Canceled }
	free := comptes.Compte{ID: "f", Adresse: "moi@free.example", Mode: comptes.ModeMotDePasseIMAP, Hote: "imap.free.fr", Port: 993}
	if opt := a.optionsEcriture(free); !opt.LectureSeule || opt.Jeton != nil || opt.MotDePasse == nil || opt.Hote != "imap.free.fr" || opt.Classer == nil {
		t.Errorf("boite IMAP sans ecritures : %+v", opt)
	}
	free.Ecritures = true
	if opt := a.optionsEcriture(free); opt.LectureSeule || opt.Jeton != nil || opt.MotDePasse == nil || opt.Hote != "imap.free.fr" || opt.Classer == nil {
		t.Errorf("boite IMAP aux ecritures ouvertes : %+v", opt)
	}
	// La lecture, elle, reste toujours verrouillee.
	if opt := a.optionsLecture(free, false); !opt.LectureSeule {
		t.Errorf("options de lecture sans verrou : %+v", opt)
	}
	ms := comptes.Compte{ID: "m", Adresse: "moi@hotmail.example", Mode: comptes.ModeOAuthMicrosoft, Ecritures: false}
	if opt := a.optionsEcriture(ms); opt.LectureSeule || opt.Jeton == nil || opt.MotDePasse != nil || opt.Hote != "" {
		t.Errorf("boite Outlook : %+v", opt)
	}
	gmail := comptes.Compte{ID: "g", Adresse: "moi@gmail.example", Mode: comptes.ModeMotDePasseApp, Ecritures: true}
	for _, x := range []struct {
		c       comptes.Compte
		attendu bool
	}{{free, true}, {ms, true}, {gmail, false}, {comptes.Compte{Mode: comptes.ModeMotDePasseIMAP}, false}} {
		if ecrituresOuvertes(x.c) != x.attendu {
			t.Errorf("ecritures ouvertes pour %q (%v) : attendu %v", x.c.Mode, x.c.Ecritures, x.attendu)
		}
	}
	_ = synchro.ErrLectureSeule
}
