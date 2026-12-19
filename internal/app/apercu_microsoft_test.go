package app

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/synchro"
)

// Apercu d'un message Outlook, de bout en bout : texte et pieces jointes lus
// a la demande, en lecture seule, sans rien changer au cache ; jeton d'acces
// reutilise d'un apercu au suivant ; message parti, dossier renumerote,
// compte a reconnecter ; un apercu chasse le precedent.
func TestApercuMessageMicrosoft(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	j := func(jour int) time.Time { return time.Date(2024, 5, jour, 8, 0, 0, 0, time.UTC) }
	o := &imaptest.Outlook{
		Adresse: "apercu@hotmail.example", Jeton: "ACCES-1",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 31, Contenu: []imaptest.Message{
				{UID: 4, Taille: 1000, Date: j(1), De: "a@x.example", Objet: "un"},
				{UID: 7, Taille: 9000, Date: j(2), De: "b@y.example", Objet: "deux", PJ: 6000},
			}},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, UIDValidity: 32, Contenu: []imaptest.Message{
				{UID: 7, Taille: 400, Date: j(3), De: "pub@z.example", Objet: "trois"},
			}},
		},
	}
	a := appMicrosoft(t, f, o)
	fin := make(chan FinSynchro, 4)
	a.emettre = func(nom string, d any) {
		if x, ok := d.(FinSynchro); ok && (nom == EvTerminee || nom == EvErreur) {
			fin <- x
		}
	}
	a.DemarrerConnexionMicrosoft("apercu@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Apercu", Adresse: "apercu@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	supprime := false
	t.Cleanup(func() {
		if supprime {
			return
		}
		if err := a.SupprimerCompte(cv.ID); err != nil {
			t.Errorf("suppression du compte : %v", err)
		}
	})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case x := <-fin:
		if x.Code != "" || x.Lus != 3 {
			t.Fatalf("synchro : %+v", x)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("la synchro ne se termine pas")
	}
	for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(cv.ID); time.Sleep(time.Millisecond) {
		if time.Now().After(limite) {
			t.Fatal("la synchro terminee reste en cours")
		}
	}
	// uidDe : identifiant (du cache) du message d'objet donne.
	uidDe := func(objet string) uint32 {
		t.Helper()
		idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille"})
		if err != nil {
			t.Fatal(err)
		}
		for _, uid := range idx.UIDs {
			d, err := a.DetailCarte(cv.ID, cache.RequeteDetail{UID: uid, Metrique: "taille"})
			if err != nil {
				t.Fatal(err)
			}
			if d.Message != nil && d.Message.Objet == objet {
				return uid
			}
		}
		t.Fatalf("message %q introuvable", objet)
		return 0
	}
	etat := func() string {
		t.Helper()
		d, err := a.DetailCarte(cv.ID, cache.RequeteDetail{Metrique: "taille"})
		if err != nil {
			t.Fatal(err)
		}
		l, err := a.DetailCarte(cv.ID, cache.RequeteDetail{Metrique: "taille", Lecture: "nonlu"})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join([]string{strconv.Itoa(d.Nombre), strconv.Itoa(int(d.Taille)), strconv.Itoa(l.Nombre)}, " ")
	}
	deux, trois := uidDe("deux"), uidDe("trois")
	avant := etat()
	jetonsAvant := len(f.demandes)

	// Le message avec piece jointe : texte, piece nommee, deux lectures.
	o.OublierCommandes()
	r := a.ApercuMessageOutlook(cv.ID, deux)
	if !r.OK || r.Code != "" || r.Texte != "Bonjour,\n\nCeci est le message « deux ».\n\nBonne journée" || r.Tronque || r.DepuisHTML || r.Incomplet {
		t.Fatalf("apercu : %+v", r)
	}
	if len(r.Pieces) != 1 || r.Pieces[0] != (PieceApercu{Nom: "piece.pdf", Type: "pdf", Taille: 6000 * 57 / 78}) {
		t.Fatalf("pieces : %+v", r.Pieces)
	}
	attendues := []string{"CAPABILITY", "AUTHENTICATE XOAUTH2", "CAPABILITY", `EXAMINE "Inbox"`, "UID FETCH 7 (UID BODYSTRUCTURE)", "UID FETCH 7 (UID BODY.PEEK[1]<0.262144>)"}
	if cmds := o.Commandes(); strings.Join(cmds, "|") != strings.Join(attendues, "|") {
		t.Fatalf("commandes : %q", cmds)
	}
	o.VerifierLectureSeule(t)

	// Meme UID dans un autre dossier : c'est bien le message de la corbeille
	// qui est lu. Le jeton d'acces du premier apercu ressert.
	o.OublierCommandes()
	r = a.ApercuMessageOutlook(cv.ID, trois)
	if !r.OK || !strings.Contains(r.Texte, "« trois »") || r.Pieces == nil || len(r.Pieces) != 0 {
		t.Fatalf("apercu de la corbeille : %+v", r)
	}
	if cmds := o.Commandes(); len(cmds) != 6 || cmds[3] != `EXAMINE "Deleted"` {
		t.Fatalf("commandes : %q", cmds)
	}
	if n := len(f.demandes) - jetonsAvant; n != 1 {
		t.Fatalf("%d demandes de jeton pour deux apercus, attendu 1", n)
	}
	// Rien n'a change dans le cache : ni messages, ni tailles, ni lus.
	if apres := etat(); apres != avant {
		t.Fatalf("cache modifie par l'apercu : %s puis %s", avant, apres)
	}

	// Le jeton garde n'est plus accepte : un seul nouvel essai, jeton neuf.
	f.mu.Lock()
	f.jetons = []string{`{"access_token":"ACCES-2","refresh_token":"RAFRAICHIR-2","expires_in":3600}`}
	f.mu.Unlock()
	o.Modifier(func(o *imaptest.Outlook) { o.Jeton = "ACCES-2" })
	jetonsAvant = len(f.demandes)
	if r = a.ApercuMessageOutlook(cv.ID, deux); !r.OK {
		t.Fatalf("apercu apres expiration du jeton : %+v", r)
	}
	if n := len(f.demandes) - jetonsAvant; n != 1 {
		t.Fatalf("%d demandes de jeton apres expiration, attendu 1", n)
	}

	// Message inconnu du cache ; compte inconnu.
	if r = a.ApercuMessageOutlook(cv.ID, 4000000); r.OK || r.Code != apercuAbsent || r.Pieces == nil {
		t.Fatalf("message inconnu : %+v", r)
	}
	if r = a.ApercuMessageOutlook("inconnu", deux); r.OK || r.Code != synchro.ErreurAutre {
		t.Fatalf("compte inconnu : %+v", r)
	}

	// Le message a quitte son dossier depuis la synchro.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("Inbox")
		d.Contenu = d.Contenu[:1]
	})
	if r = a.ApercuMessageOutlook(cv.ID, deux); r.OK || r.Code != apercuAbsent || r.Texte != "" {
		t.Fatalf("message parti : %+v", r)
	}
	// Le dossier a ete renumerote : ses UID ne designent plus les memes
	// messages, rien n'est lu.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Deleted").UIDValidity = 99 })
	o.OublierCommandes()
	if r = a.ApercuMessageOutlook(cv.ID, trois); r.OK || r.Code != apercuNumerotation {
		t.Fatalf("dossier renumerote : %+v", r)
	}
	for _, cmd := range o.Commandes() {
		if strings.HasPrefix(cmd, "UID FETCH") {
			t.Fatalf("lecture dans un dossier renumerote : %q", cmd)
		}
	}
	// Le dossier a disparu.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossiers = o.Dossiers[:1] })
	if r = a.ApercuMessageOutlook(cv.ID, trois); r.OK || r.Code != apercuAbsent {
		t.Fatalf("dossier disparu : %+v", r)
	}

	// Un apercu demande pendant qu'un autre attend le chasse.
	un := uidDe("un")
	bloque := make(chan struct{})
	appels := 0
	connecter := a.connecterIMAP
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) {
		if appels++; appels == 1 {
			close(bloque)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return connecter(ctx)
	}
	premier := make(chan ApercuMessageMS, 1)
	go func() { premier <- a.ApercuMessageOutlook(cv.ID, un) }()
	<-bloque
	if r = a.ApercuMessageOutlook(cv.ID, un); !r.OK || !strings.Contains(r.Texte, "« un »") {
		t.Fatalf("second apercu : %+v", r)
	}
	select {
	case r = <-premier:
		if r.OK || r.Code != synchro.ErreurAnnulee {
			t.Fatalf("premier apercu : %+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("le premier apercu n'a pas ete chasse")
	}
	a.connecterIMAP = connecter
	a.mu.Lock()
	restes := len(a.apercus)
	a.mu.Unlock()
	if restes != 0 {
		t.Fatalf("%d apercus encore notes en cours", restes)
	}

	// Le compte doit etre reconnecte : pas de jeton, pas de lecture.
	a.oublierApercu(cv.ID)
	f.mu.Lock()
	f.jetons = []string{`{"error":"invalid_grant","error_description":"AADSTS70000"}`}
	f.mu.Unlock()
	if r = a.ApercuMessageOutlook(cv.ID, un); r.OK || r.Code != erreurMSReconnexion {
		t.Fatalf("compte a reconnecter : %+v", r)
	}

	// Compte reconnecte, puis supprime : le jeton d'acces garde pour les
	// apercus quitte la memoire a chaque fois.
	gardes := func() int {
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.jetonsApercu)
	}
	f.mu.Lock()
	f.jetons = []string{msJetons}
	f.mu.Unlock()
	o.Modifier(func(o *imaptest.Outlook) { o.Jeton = "ACCES-1" })
	a.DemarrerConnexionMicrosoft("apercu@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("reconnexion : %+v", r)
	}
	if _, err := a.AjouterCompte(NouveauCompte{Nom: "Apercu", Adresse: "apercu@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft}); err != nil {
		t.Fatal(err)
	}
	if r = a.ApercuMessageOutlook(cv.ID, un); !r.OK || gardes() != 1 {
		t.Fatalf("apercu apres reconnexion : %+v, %d jetons gardes", r, gardes())
	}
	a.DemarrerConnexionMicrosoft("apercu@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("seconde reconnexion : %+v", r)
	}
	if _, err := a.AjouterCompte(NouveauCompte{Nom: "Apercu", Adresse: "apercu@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft}); err != nil {
		t.Fatal(err)
	}
	if gardes() != 0 {
		t.Fatal("jeton d'apercu garde apres la reconnexion du compte")
	}
	if r = a.ApercuMessageOutlook(cv.ID, un); !r.OK || gardes() != 1 {
		t.Fatalf("apercu apres la seconde reconnexion : %+v", r)
	}
	if err := a.SupprimerCompte(cv.ID); err != nil {
		t.Fatal(err)
	}
	supprime = true
	if gardes() != 0 {
		t.Fatal("jeton d'apercu garde apres la suppression du compte")
	}
	if r = a.ApercuMessageOutlook(cv.ID, un); r.OK {
		t.Fatalf("apercu d'un compte supprime : %+v", r)
	}
}

// Un compte Gmail n'a pas d'apercu.
func TestApercuGmailMessageInconnu(t *testing.T) {
	a := NewApp()
	b := &imaptest.Boite{UIDValidity: 1}
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) { return b.Connecter(t), nil }
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "G", Adresse: "apercu-gmail@example.invalid", MotDePasse: "x"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	// Message inconnu du cache : refuse sans rien demander au serveur.
	if r := a.ApercuMessageOutlook(cv.ID, 1); r.OK || r.Code != apercuAbsent {
		t.Fatalf("apercu d'un message inconnu d'un compte Gmail : %+v", r)
	}
}
