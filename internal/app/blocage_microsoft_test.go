package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/synchro"
)

// Expediteurs bloques d'une boite Outlook, de bout en bout : blocage, puis
// application apres chaque synchro (boite de reception seulement, messages
// arrives depuis le blocage), plafond, journal, deblocage, echecs.
func TestBlocagesMicrosoft(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	jour := func(j int) time.Time { return time.Date(2024, 5, j, 8, 0, 0, 0, time.UTC) }
	o := &imaptest.Outlook{
		Adresse: "blocages@hotmail.example", Jeton: "ACCES-1",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 91, Contenu: []imaptest.Message{
				{UID: 1, Taille: 100, Date: jour(1), De: "Veepee <lettre@veepee.example>", Objet: "vente ancienne"},
				{UID: 2, Taille: 200, Date: jour(2), De: "Veepee <lettre@veepee.example>", Objet: "vente ancienne 2"},
				{UID: 3, Taille: 300, Date: jour(3), De: "Shein <info@shein.example>", Objet: "promo ancienne"},
				{UID: 4, Taille: 40, Date: jour(4), De: "Julien <julien@gmail.example>", Objet: "dimanche"},
				{UID: 5, Taille: 50, Date: jour(4), De: "Moi <Blocages@hotmail.example>", Objet: "note a moi"},
			}},
			{Nom: "Archive", Attributs: `\HasNoChildren \Archive`, UIDValidity: 92},
			{Nom: "Junk", Attributs: `\HasNoChildren \Junk`, UIDValidity: 93},
			{Nom: "Sent", Attributs: `\HasNoChildren \Sent`, UIDValidity: 94, Contenu: []imaptest.Message{
				{UID: 1, Taille: 5, Date: jour(4), De: "blocages@hotmail.example", A: "julien@gmail.example", Objet: "re dimanche"},
			}},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, UIDValidity: 95},
		},
	}
	a := appMicrosoft(t, f, o)
	finSynchro := make(chan FinSynchro, 16)
	finBlocages := make(chan ResultatBlocages, 16)
	finEcriture := make(chan FinCorbeille, 16)
	var muAvancement sync.Mutex
	avancements := map[string]bool{} // actions annoncees avec l'avancement d'une ecriture
	a.emettre = func(nom string, d any) {
		switch x := d.(type) {
		case ProgressionCorbeille:
			muAvancement.Lock()
			avancements[x.Action] = true
			muAvancement.Unlock()
		case FinSynchro:
			if nom == EvTerminee || nom == EvErreur {
				finSynchro <- x
			}
		case ResultatBlocages:
			if nom != EvBlocages {
				t.Errorf("resultat de blocage emis sous le nom %q", nom)
			}
			finBlocages <- x
		case FinCorbeille:
			finEcriture <- x
		}
	}
	a.DemarrerConnexionMicrosoft("blocages@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Blocages", Adresse: "blocages@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	attendreSynchro := func() FinSynchro {
		t.Helper()
		select {
		case x := <-finSynchro:
			for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(cv.ID); time.Sleep(time.Millisecond) {
				if time.Now().After(limite) {
					t.Fatal("la synchro terminee reste en cours")
				}
			}
			return x
		case <-time.After(10 * time.Second):
			t.Fatal("la synchro ne se termine pas")
			return FinSynchro{}
		}
	}
	synchroniser := func() {
		t.Helper()
		if err := a.LancerSynchro(cv.ID); err != nil {
			t.Fatal(err)
		}
		if x := attendreSynchro(); x.Code != "" {
			t.Fatalf("synchro : %+v", x)
		}
	}
	attendreBlocages := func() ResultatBlocages {
		t.Helper()
		select {
		case x := <-finBlocages:
			return x
		case <-time.After(10 * time.Second):
			t.Fatal("les blocages ne sont pas appliques")
			return ResultatBlocages{}
		}
	}
	// calme : ni blocage annonce ni ecriture dans la boite.
	calme := func(quand string) {
		t.Helper()
		time.Sleep(60 * time.Millisecond)
		select {
		case x := <-finBlocages:
			t.Fatalf("%s : blocages appliques (%+v)", quand, x)
		default:
		}
		if e := o.Ecritures(); len(e) != 0 {
			t.Fatalf("%s : ecritures %q", quand, e)
		}
	}
	parDossier := func() map[string]int {
		t.Helper()
		n, err := a.Carte(cv.ID, cache.RequeteCarte{Axes: []string{"dossier"}, Metrique: "nombre"})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, x := range n.Noeuds {
			out[x.Cle] = x.Nombre
		}
		return out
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
	// arrive : un nouveau message dans un dossier de la fausse boite, date de
	// maintenant (donc d'apres les blocages).
	prochain := uint32(100)
	arrive := func(dossier, de, objet string) {
		prochain++
		uid := prochain
		o.Modifier(func(o *imaptest.Outlook) {
			for i := range o.Dossiers {
				if o.Dossiers[i].Nom == dossier {
					o.Dossiers[i].Contenu = append(o.Dossiers[i].Contenu, imaptest.Message{UID: uid, Taille: 1000, Date: time.Now().Add(time.Minute), De: de, Objet: objet})
				}
			}
		})
	}
	synchroniser()
	calme("premiere synchro, personne n'est bloque")

	// 1. Apercu puis blocage. L'adresse du compte et ce qui n'est pas une
	// adresse sont ignores ; bloquer deux fois ne change rien.
	ap, err := a.ApercuBlocageOutlook(cv.ID, uidsDe("vente ancienne", "promo ancienne", "dimanche", "re dimanche", "note a moi"))
	wantAp := []LigneBlocage{
		{Adresse: "info@shein.example", Nom: "Shein", Messages: 1},
		{Adresse: "julien@gmail.example", Nom: "Julien", Messages: 1},
		{Adresse: "lettre@veepee.example", Nom: "Veepee", Messages: 2},
	}
	if err != nil || !slices.Equal(ap.Lignes, wantAp) || ap.Autres != 0 {
		t.Fatalf("apercu du blocage : %+v %v", ap, err)
	}
	if n, err := a.BloquerExpediteursOutlook(cv.ID, []string{" Lettre@Veepee.example ", "info@shein.example", "BLOCAGES@hotmail.example", "", "pas une adresse", "lettre@veepee.example"}); err != nil || n != 2 {
		t.Fatalf("blocage : %d %v", n, err)
	}
	if n, err := a.BloquerExpediteursOutlook(cv.ID, []string{"info@shein.example"}); err != nil || n != 0 {
		t.Fatalf("second blocage : %d %v", n, err)
	}
	e, err := a.BlocagesOutlook(cv.ID)
	if err != nil || len(e.Bloques) != 2 || e.EnAttente != 0 || e.Plafond != plafondBlocage || len(e.Journal) != 0 {
		t.Fatalf("etat des blocages : %+v %v", e, err)
	}
	noms := map[string]string{}
	for _, b := range e.Bloques {
		noms[b.Adresse] = b.Nom
		if time.Since(time.Unix(b.Depuis, 0)) > time.Minute || b.Deplaces != 0 {
			t.Fatalf("blocage : %+v", b)
		}
	}
	if noms["lettre@veepee.example"] != "Veepee" || noms["info@shein.example"] != "Shein" {
		t.Fatalf("bloques : %+v", e.Bloques)
	}
	if ap, err = a.ApercuBlocageOutlook(cv.ID, uidsDe("vente ancienne", "dimanche")); err != nil || len(ap.Lignes) != 2 || ap.Lignes[0].Adresse != "julien@gmail.example" || ap.Lignes[0].Deja || !ap.Lignes[1].Deja {
		t.Fatalf("apercu apres blocage : %+v %v", ap, err)
	}

	// 2. Les messages deja la ne bougent pas.
	synchroniser()
	calme("synchro apres blocage, rien de nouveau")

	// 3. Du nouveau arrive : seuls les messages des expediteurs bloques, dans
	// la boite de reception, partent au courrier indesirable.
	arrive("Inbox", "Veepee <lettre@veepee.example>", "vente nouvelle")
	arrive("Inbox", "Shein <info@shein.example>", "promo nouvelle")
	arrive("Inbox", "Julien <julien@gmail.example>", "lundi")
	arrive("Archive", "Veepee <lettre@veepee.example>", "vente rangee")
	o.OublierCommandes()
	synchroniser()
	r := attendreBlocages()
	if r != (ResultatBlocages{Compte: cv.ID, Deplaces: 2, Expediteurs: 2}) {
		t.Fatalf("blocages appliques : %+v", r)
	}
	if x := <-finEcriture; x.Action != actionBlocage || x.Vidage || x.Resultat.Deplaces != 2 {
		t.Fatalf("fin de l'ecriture : %+v", x)
	}
	// L'avancement dit de quelle ecriture il s'agit : l'ecran ne le montre
	// pas comme une mise a la corbeille.
	muAvancement.Lock()
	if len(avancements) != 1 || !avancements[actionBlocage] {
		t.Fatalf("actions annoncees avec l'avancement : %v", avancements)
	}
	muAvancement.Unlock()
	if e := o.Ecritures(); len(e) != 1 || !strings.HasPrefix(e[0], "UID MOVE ") || !strings.HasSuffix(e[0], ` "Junk"`) {
		t.Fatalf("ecritures : %q", e)
	}
	// La synchro de rattrapage retrouve les messages au courrier
	// indesirable, et n'applique pas les blocages une seconde fois.
	if x := attendreSynchro(); x.Code != "" {
		t.Fatalf("synchro de rattrapage : %+v", x)
	}
	o.OublierCommandes()
	calme("apres la synchro de rattrapage")
	if got := parDossier(); got["Inbox"] != 6 || got["Junk"] != 2 || got["Archive"] != 1 {
		t.Fatalf("carte apres blocages : %v", got)
	}
	if e, err = a.BlocagesOutlook(cv.ID); err != nil || len(e.Journal) != 2 || e.Journal[0].Nombre != 1 || e.Journal[1].Nombre != 1 {
		t.Fatalf("journal : %+v %v", e.Journal, err)
	}
	for _, b := range e.Bloques {
		if b.Deplaces != 1 {
			t.Fatalf("total par expediteur : %+v", e.Bloques)
		}
	}
	// Rien de nouveau : rien ne bouge.
	synchroniser()
	calme("synchro sans nouveau message")

	// 4. Une seconde fois (la retenue d'apres ecriture est levee), puis un
	// expediteur debloque : ses messages restent.
	if err := a.DebloquerExpediteurOutlook(cv.ID, " INFO@shein.example"); err != nil {
		t.Fatal(err)
	}
	arrive("Inbox", "Veepee <lettre@veepee.example>", "vente nouvelle 2")
	arrive("Inbox", "Shein <info@shein.example>", "promo nouvelle 2")
	synchroniser()
	if r = attendreBlocages(); r.Deplaces != 1 || r.Expediteurs != 1 || r.Code != "" {
		t.Fatalf("seconde application : %+v", r)
	}
	<-finEcriture
	attendreSynchro()
	o.OublierCommandes()
	if got := parDossier(); got["Inbox"] != 7 || got["Junk"] != 3 {
		t.Fatalf("carte apres deblocage : %v", got)
	}
	if e, err = a.BlocagesOutlook(cv.ID); err != nil || len(e.Bloques) != 1 || e.Bloques[0].Adresse != "lettre@veepee.example" || e.Bloques[0].Deplaces != 2 || len(e.Journal) != 3 {
		t.Fatalf("apres deblocage : %+v %v", e, err)
	}

	// 5. La synchro qui suit une application ne les applique pas une seconde
	// fois, meme s'il reste a faire : c'est la suivante qui s'en charge.
	arrive("Inbox", "Veepee <lettre@veepee.example>", "vente nouvelle 3")
	a.mu.Lock()
	a.blocageFait[cv.ID] = true
	a.mu.Unlock()
	synchroniser()
	calme("synchro juste apres une application")
	a.mu.Lock()
	retenue := a.blocageFait[cv.ID]
	a.mu.Unlock()
	if retenue {
		t.Fatal("la retenue d'apres application n'est pas levee par la synchro")
	}
	// Une autre ecriture occupe le compte : pas d'application, pas
	// d'annonce ; la prochaine synchro s'en chargera.
	a.mu.Lock()
	a.corbeilles[cv.ID] = &ProgressionCorbeille{Compte: cv.ID}
	a.mu.Unlock()
	if r = a.appliquerBlocages(cv.ID, false); r.Code != "en_cours" || r.Deplaces != 0 {
		t.Fatalf("application pendant une autre ecriture : %+v", r)
	}
	a.mu.Lock()
	delete(a.corbeilles, cv.ID)
	retenue = a.blocageFait[cv.ID]
	a.mu.Unlock()
	if retenue {
		t.Fatal("une application qui n'a rien deplace retient la suivante")
	}
	calme("application pendant une autre ecriture")

	// 6. Le serveur ne designe plus de courrier indesirable : rien ne
	// bouge, l'echec est annonce, et l'application suivante n'est pas
	// retenue.
	o.Modifier(func(o *imaptest.Outlook) {
		for i := range o.Dossiers {
			if o.Dossiers[i].Nom == "Junk" {
				o.Dossiers[i].Attributs = `\HasNoChildren`
			}
		}
	})
	synchroniser()
	if r = attendreBlocages(); r.Code != "indesirables_absent" || r.Deplaces != 0 || r.Compte != cv.ID {
		t.Fatalf("sans dossier de courrier indesirable : %+v", r)
	}
	<-finEcriture
	if e := o.Ecritures(); len(e) != 0 {
		t.Fatalf("ecritures sans dossier de courrier indesirable : %q", e)
	}
	o.Modifier(func(o *imaptest.Outlook) {
		for i := range o.Dossiers {
			if o.Dossiers[i].Nom == "Junk" {
				o.Dossiers[i].Attributs = `\HasNoChildren \Junk`
			}
		}
	})
	synchroniser()
	if r = attendreBlocages(); r.Code != "" || r.Deplaces != 1 {
		t.Fatalf("application apres l'echec : %+v", r)
	}
	<-finEcriture
	attendreSynchro()
	o.OublierCommandes()

	// 6 bis. Le serveur refuse un des messages : l'autre part, le
	// deplacement partiel n'est attribue a personne au journal, et la
	// synchro de rattrapage ne retente pas tout de suite.
	arrive("Inbox", "Veepee <lettre@veepee.example>", "vente refusee")
	refuse := prochain
	arrive("Inbox", "Veepee <lettre@veepee.example>", "vente acceptee")
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").RefusEcriture = map[uint32]bool{refuse: true} })
	synchroniser()
	if r = attendreBlocages(); r.Deplaces != 1 || r.Refuses != 1 || r.Expediteurs != 0 || r.Code != "" {
		t.Fatalf("deplacement partiel : %+v", r)
	}
	<-finEcriture
	attendreSynchro()
	o.OublierCommandes()
	calme("synchro de rattrapage apres un deplacement partiel")
	if e, err = a.BlocagesOutlook(cv.ID); err != nil || e.Journal[0].Adresse != "" || e.Journal[0].Nombre != 1 {
		t.Fatalf("journal d'un deplacement partiel : %+v %v", e.Journal[0], err)
	}
	// A la synchro suivante, il est retente ; le refus leve, il part.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").RefusEcriture = nil })
	synchroniser()
	if r = attendreBlocages(); r.Deplaces != 1 || r.Refuses != 0 || r.Expediteurs != 1 {
		t.Fatalf("nouvel essai apres un refus : %+v", r)
	}
	<-finEcriture
	attendreSynchro()
	o.OublierCommandes()

	// 7. Plafond : au-dela de plafondBlocage messages d'un coup, rien ne
	// part sans confirmation.
	for i := 0; i <= plafondBlocage; i++ {
		arrive("Inbox", "Veepee <lettre@veepee.example>", fmt.Sprintf("rafale %03d", i))
	}
	synchroniser()
	if r = attendreBlocages(); r != (ResultatBlocages{Compte: cv.ID, EnAttente: plafondBlocage + 1, Expediteurs: 1}) {
		t.Fatalf("au-dela du plafond : %+v", r)
	}
	calme("au-dela du plafond")
	if e, err = a.BlocagesOutlook(cv.ID); err != nil || e.EnAttente != plafondBlocage+1 {
		t.Fatalf("en attente : %+v %v", e, err)
	}
	journalAvant := len(e.Journal)
	if r = a.AppliquerBlocagesOutlook(cv.ID); r.Code != "" || r.Deplaces != plafondBlocage+1 || r.Expediteurs != 1 || r.EnAttente != 0 {
		t.Fatalf("application confirmee : %+v", r)
	}
	if x := attendreBlocages(); x != r {
		t.Fatalf("annonce de l'application confirmee : %+v", x)
	}
	<-finEcriture
	attendreSynchro()
	if e, err = a.BlocagesOutlook(cv.ID); err != nil || e.EnAttente != 0 || len(e.Journal) != journalAvant+1 || e.Journal[0].Nombre != plafondBlocage+1 || e.Journal[0].Adresse != "lettre@veepee.example" {
		t.Fatalf("apres l'application confirmee : en attente %d, journal %+v (%v)", e.EnAttente, e.Journal[0], err)
	}
	// Juste au plafond : cela part sans confirmation.
	o.OublierCommandes()
	for i := 0; i < plafondBlocage; i++ {
		arrive("Inbox", "Veepee <lettre@veepee.example>", fmt.Sprintf("seconde rafale %03d", i))
	}
	synchroniser()
	if r = attendreBlocages(); r.Deplaces != plafondBlocage || r.EnAttente != 0 || r.Code != "" {
		t.Fatalf("juste au plafond : %+v", r)
	}
	<-finEcriture
	attendreSynchro()
	// Des messages que le serveur ne laisse pas partir n'attendent pas de
	// confirmation tant qu'ils ne depassent pas le plafond : ils seront
	// retentes a la synchro suivante.
	refuses := map[uint32]bool{}
	for i := 0; i < plafondBlocage; i++ {
		arrive("Inbox", "Veepee <lettre@veepee.example>", fmt.Sprintf("rafale refusee %03d", i))
		refuses[prochain] = true
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").RefusEcriture = refuses })
	synchroniser()
	// (Le serveur refuse tout : l'ecriture s'arrete sur son erreur.)
	if r = attendreBlocages(); r.Deplaces != 0 || r.Code == "" || r.EnAttente != 0 {
		t.Fatalf("rafale refusee par le serveur : %+v", r)
	}
	<-finEcriture
	if e, err = a.BlocagesOutlook(cv.ID); err != nil || e.EnAttente != 0 {
		t.Fatalf("en attente apres des refus du serveur : %d (%v)", e.EnAttente, err)
	}
}

// Une boite Gmail a ses expediteurs bloques, meme avant sa premiere synchro
// (gmail_ecritures_test.go les suit de bout en bout) ; un compte inconnu n'en
// a pas.
func TestBlocagesGmailAvantSynchro(t *testing.T) {
	a := NewApp()
	b := &imaptest.Boite{UIDValidity: 1}
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) { return b.Connecter(t), nil }
	annonces := 0
	a.emettre = func(nom string, d any) {
		if nom == EvBlocages {
			annonces++
		}
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "G", Adresse: "blocages-gmail@example.invalid", MotDePasse: "x"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	if n, err := a.BloquerExpediteursOutlook(cv.ID, []string{"x@y.example", "blocages-gmail@example.invalid", "pas une adresse"}); err != nil || n != 1 {
		t.Fatalf("blocage sur un compte Gmail : %d %v", n, err)
	}
	if e, err := a.BlocagesOutlook(cv.ID); err != nil || len(e.Bloques) != 1 || e.Bloques[0].Adresse != "x@y.example" || e.EnAttente != 0 {
		t.Fatalf("etat des blocages : %+v %v", e, err)
	}
	// Rien a deplacer : rien n'est annonce, aucune session.
	if r := a.AppliquerBlocagesOutlook(cv.ID); r.Code != "" || r.Deplaces != 0 || annonces != 0 {
		t.Fatalf("application sans message : %+v, %d annonces", r, annonces)
	}
	if err := a.DebloquerExpediteurOutlook(cv.ID, "x@y.example"); err != nil {
		t.Fatal(err)
	}
	if e, err := a.BlocagesOutlook(cv.ID); err != nil || len(e.Bloques) != 0 {
		t.Fatalf("etat apres deblocage : %+v %v", e, err)
	}
	if n, err := a.BloquerExpediteursOutlook("inconnu", []string{"x@y.example"}); err == nil || n != 0 {
		t.Fatalf("blocage sur un compte inconnu : %d %v", n, err)
	}
	if r := a.AppliquerBlocagesOutlook("inconnu"); r.Code != synchro.ErreurAutre || r.Deplaces != 0 || annonces != 1 {
		t.Fatalf("application sur un compte inconnu : %+v, %d annonces", r, annonces)
	}
}
