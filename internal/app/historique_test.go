package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/desinscription"
	"github.com/louis49/purgatorius/internal/historique"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/store"
)

// registreAPart : un dossier de donnees propre au test (registre des comptes
// et historique), pour ne rien voir de ce que laissent les autres tests.
func registreAPart(t *testing.T) {
	t.Helper()
	ancien, err := store.Dir()
	if err != nil {
		t.Fatal(err)
	}
	store.DefinirRacinePourTests(t.TempDir())
	t.Cleanup(func() { store.DefinirRacinePourTests(ancien) })
}

// resume : une ligne de l'historique, sans sa date ni le nom du compte.
func resume(e historique.Entree) string {
	return fmt.Sprintf("%s|%s|%s|%d|%d|%d|%s|%s", e.Action, e.Mode, e.Issue, e.Nombre, e.Taille, e.Laisses, e.Code, e.Qui)
}

// Les regles de ce qui se note d'une ecriture : rien quand rien n'a ete
// tente, « fait », « partiel » ou « echec » sinon.
func TestNoterEcriture(t *testing.T) {
	registreAPart(t)
	a := NewApp()
	// Rien n'a ete tente : rien n'est note.
	for _, r := range []ResultatCorbeille{
		{},
		{Code: "ecart"},
		{Code: "en_cours"},
		{Absents: 3},
	} {
		a.noterEcriture("c1", historique.Corbeille, historique.Manuel, r, "")
	}
	if l, err := historique.Lire(); err != nil || len(l) != 0 {
		t.Fatalf("notes pour rien : %+v %v", l, err)
	}
	cas := []struct {
		r    ResultatCorbeille
		want string
	}{
		{ResultatCorbeille{Deplaces: 4, Taille: 400}, "corbeille|manuel|fait|4|400|0||"},
		{ResultatCorbeille{Deplaces: 4, Taille: 400, Absents: 2}, "corbeille|manuel|fait|4|400|0||"},
		{ResultatCorbeille{Deplaces: 3, Taille: 300, Refuses: 1}, "corbeille|manuel|partiel|3|300|1||"},
		{ResultatCorbeille{Deplaces: 3, Taille: 300, Ambigus: 2}, "corbeille|manuel|partiel|3|300|2||"},
		{ResultatCorbeille{Deplaces: 2, Taille: 200, Code: "reseau"}, "corbeille|manuel|partiel|2|200|0|reseau|"},
		{ResultatCorbeille{Code: "reseau"}, "corbeille|manuel|echec|0|0|0|reseau|"},
		{ResultatCorbeille{Refuses: 5}, "corbeille|manuel|echec|0|0|5||"},
		{ResultatCorbeille{Refuses: 1, Ambigus: 1, Code: "ecart"}, "corbeille|manuel|echec|0|0|2|ecart|"},
	}
	for _, c := range cas {
		a.noterEcriture("c1", historique.Corbeille, historique.Manuel, c.r, "")
	}
	l, err := historique.Lire()
	if err != nil || len(l) != len(cas) {
		t.Fatalf("lignes : %d %v", len(l), err)
	}
	for i, c := range cas {
		// Lire rend la plus recente d'abord (a date egale, la derniere ecrite).
		if got := resume(l[len(cas)-1-i]); got != c.want {
			t.Errorf("%+v : %s, attendu %s", c.r, got, c.want)
		}
	}
	if d := time.Now().Unix() - l[0].Date; d < 0 || d > 60 {
		t.Fatalf("date de la ligne : %d", l[0].Date)
	}
	// Le mode et l'expediteur sont gardes.
	a.noterEcriture("c1", historique.BlocageDeplace, historique.Auto, ResultatCorbeille{Deplaces: 1, Taille: 9}, "lettre@veepee.example")
	if l, _ = historique.Lire(); resume(l[0]) != "blocage_deplace|auto|fait|1|9|0||lettre@veepee.example" {
		t.Fatalf("mode et expediteur : %s", resume(l[0]))
	}
	// Une demarche : faite, ou en echec avec son code.
	a.noterDemarche("c1", historique.Desinscription, "a@b.example", true, "")
	a.noterDemarche("c1", historique.Lien, "a@b.example", false, "refus")
	l, _ = historique.Lire()
	if resume(l[1]) != "desinscription|manuel|fait|0|0|0||a@b.example" || resume(l[0]) != "lien|manuel|echec|0|0|0|refus|a@b.example" {
		t.Fatalf("demarches : %s / %s", resume(l[1]), resume(l[0]))
	}
}

// L'historique, de bout en bout sur une boite Outlook : chaque action faite
// dans la boite ou aupres d'un site y laisse sa ligne, avec qui l'a lancee et
// ce qu'elle a donne. Les totaux comptent les suppressions definitives. Le
// compte supprime, son historique part.
func TestHistoriqueDesActions(t *testing.T) {
	registreAPart(t)
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	j := func(jour int) time.Time { return time.Date(2024, 5, jour, 8, 0, 0, 0, time.UTC) }
	clic := "<https://clic.veepee.example/u?id=7>"
	o := &imaptest.Outlook{
		Adresse: "historique@hotmail.example", Jeton: "ACCES-1",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 41, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: j(1), De: "Veepee <lettre@veepee.example>", Objet: "vente", Desabonnement: clic, UnClic: true},
				{UID: 2, Taille: 2000, Date: j(2), De: "Films <lettre@films.example>", Objet: "sorties", Desabonnement: "<https://films.example/stop.htm>"},
				{UID: 3, Taille: 300, Date: j(3), De: "Julien <julien@gmail.example>", Objet: "dimanche"},
				{UID: 4, Taille: 40, Date: j(4), De: "Refus <lettre@refus.example>", Objet: "refuse", Desabonnement: "<https://clic.refus.example/u>", UnClic: true},
			}},
			{Nom: "Junk", Attributs: `\HasNoChildren \Junk`, UIDValidity: 42, Contenu: []imaptest.Message{
				{UID: 1, Taille: 70, Date: j(1), De: "loto@spam.example", Objet: "gagnant"},
			}},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, UIDValidity: 43, Contenu: []imaptest.Message{
				{UID: 5, Taille: 500, Date: j(4), De: "pub@z.example", Objet: "jete"},
			}},
		},
	}
	a := appMicrosoft(t, f, o)
	a.demanderDesinscription = func(_ context.Context, lien string) error {
		if lien == "https://clic.refus.example/u" {
			return &desinscription.ErrRefus{Statut: 500}
		}
		return nil
	}
	panne := true
	a.ouvrirLien = func(context.Context, string) (desinscription.Page, error) {
		if panne {
			return desinscription.Page{}, errors.New("dial tcp: reseau coupe")
		}
		return desinscription.Page{Hote: "films.example", Type: "text/plain", Corps: []byte("Au revoir.")}, nil
	}
	finSynchro := make(chan FinSynchro, 16)
	finBlocages := make(chan ResultatBlocages, 16)
	a.emettre = func(nom string, d any) {
		switch x := d.(type) {
		case FinSynchro:
			if nom == EvTerminee || nom == EvErreur {
				finSynchro <- x
			}
		case ResultatBlocages:
			finBlocages <- x
		}
	}
	a.DemarrerConnexionMicrosoft("historique@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Histo", Adresse: "historique@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	supprime := false
	t.Cleanup(func() {
		if !supprime {
			_ = a.SupprimerCompte(cv.ID)
		}
	})
	synchroFinie := func() {
		t.Helper()
		select {
		case x := <-finSynchro:
			if x.Code != "" {
				t.Fatalf("synchro : %+v", x)
			}
			for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(cv.ID); time.Sleep(time.Millisecond) {
				if time.Now().After(limite) {
					t.Fatal("la synchro terminee reste en cours")
				}
			}
		case <-time.After(10 * time.Second):
			t.Fatal("la synchro ne se termine pas")
		}
	}
	// uidDe : numero du cache du message de cet objet.
	uidDe := func(objet string) uint32 {
		t.Helper()
		idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille"})
		if err != nil {
			t.Fatal(err)
		}
		lignes, err := a.LignesListe(cv.ID, idx.UIDs)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range lignes {
			if l.Objet == objet {
				return l.UID
			}
		}
		t.Fatalf("message %q introuvable", objet)
		return 0
	}
	lignes := func() []string {
		t.Helper()
		v, err := a.Historique()
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, len(v.Lignes))
		for i, e := range v.Lignes {
			if e.Compte != cv.ID || e.Nom != "Histo" || time.Now().Unix()-e.Date < 0 || time.Now().Unix()-e.Date > 120 {
				t.Fatalf("ligne : %+v", e)
			}
			out[len(v.Lignes)-1-i] = resume(e) // dans l'ordre des actions
		}
		return out
	}
	if v, err := a.Historique(); err != nil || len(v.Lignes) != 0 || v.Total != 0 || len(v.Comptes) != 0 || v.Conservation != 365 || v.LignesMax != historique.LignesMax {
		t.Fatalf("historique au depart : %+v %v", v, err)
	}
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	synchroFinie()

	var want []string
	verifier := func(etape string) {
		t.Helper()
		if got := lignes(); !slices.Equal(got, want) {
			t.Fatalf("%s :\n  historique %q\n  attendu    %q", etape, got, want)
		}
	}

	// 1. Mise a la corbeille (le message de Julien). Un nombre attendu faux
	// ne laisse pas de ligne : rien n'a ete tente.
	if _, err := a.EnvoyerPurgatoire(cv.ID, []uint32{uidDe("dimanche")}); err != nil {
		t.Fatal(err)
	}
	if r := a.MettreALaCorbeilleOutlook(cv.ID, []string{"Inbox"}, 9); r.Code != "ecart" {
		t.Fatalf("ecart : %+v", r)
	}
	verifier("apres un ecart")
	if r := a.MettreALaCorbeilleOutlook(cv.ID, []string{"Inbox"}, 1); r.Code != "" || r.Deplaces != 1 {
		t.Fatalf("mise a la corbeille : %+v", r)
	}
	synchroFinie()
	want = append(want, "corbeille|manuel|fait|1|300|0||")
	verifier("mise a la corbeille")

	// 2. Vidage de la corbeille : deux messages, suppression definitive.
	if r := a.ViderCorbeilleOutlook(cv.ID, 2); r.Code != "" || r.Deplaces != 2 {
		t.Fatalf("vidage de la corbeille : %+v", r)
	}
	synchroFinie()
	want = append(want, "vidage_corbeille|manuel|fait|2|800|0||")
	verifier("vidage de la corbeille")

	// 3. Mise en indesirables d'un message choisi (celui de Refus).
	if r := a.MettreEnIndesirablesOutlook(cv.ID, []uint32{uidDe("refuse")}, 1); r.Code != "" || r.Deplaces != 1 {
		t.Fatalf("mise en indesirables : %+v", r)
	}
	synchroFinie()
	want = append(want, "indesirables|manuel|fait|1|40|0||")
	verifier("mise en indesirables")

	// 4. Blocage : la ligne du blocage, puis celle des messages deplaces par
	// la synchro suivante (automatique, un seul expediteur : il est nomme).
	if n, err := a.BloquerExpediteursOutlook(cv.ID, []string{"Lettre@Veepee.example", "lettre@veepee.example"}); err != nil || n != 1 {
		t.Fatalf("blocage : %d %v", n, err)
	}
	want = append(want, "bloque|manuel|fait|0|0|0||lettre@veepee.example")
	verifier("blocage")
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("Inbox")
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 20, Taille: 600, Date: time.Now().Add(time.Minute), De: "Veepee <lettre@veepee.example>", Objet: "vente d'apres"})
	})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	synchroFinie()
	select {
	case r := <-finBlocages:
		if r.Deplaces != 1 {
			t.Fatalf("blocages appliques : %+v", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("les blocages ne sont pas appliques")
	}
	synchroFinie()
	want = append(want, "blocage_deplace|auto|fait|1|600|0||lettre@veepee.example")
	verifier("messages d'un expediteur bloque deplaces")

	// 5. Vidage du courrier indesirable : trois messages.
	if r := a.ViderIndesirablesOutlook(cv.ID, 3); r.Code != "" || r.Deplaces != 3 {
		t.Fatalf("vidage des indesirables : %+v", r)
	}
	synchroFinie()
	want = append(want, "vidage_indesirables|manuel|fait|3|710|0||")
	verifier("vidage des indesirables")

	// 6. Desinscription : une demande acceptee, une refusee par le site ;
	// l'expediteur qui ne propose rien n'a pas de ligne.
	if _, err := a.BloquerExpediteursOutlook(cv.ID, nil); err != nil {
		t.Fatal(err)
	}
	// (Le message de Refus est parti avec le courrier indesirable : il en
	// arrive un autre.)
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("Inbox")
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 21, Taille: 41, Date: j(9), De: "Refus <lettre@refus.example>", Objet: "refuse encore", Desabonnement: "<https://clic.refus.example/u>", UnClic: true})
	})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	synchroFinie()
	res := a.SeDesinscrireLettresOutlook(cv.ID, []string{"lettre@veepee.example", "lettre@refus.example", "lettre@films.example", "inconnu@nulle-part.example"})
	if len(res) != 4 || !res[0].OK || res[1].Code != "refus" || res[2].Code != "change" || res[3].Code != "change" {
		t.Fatalf("desinscriptions : %+v", res)
	}
	want = append(want, "desinscription|manuel|fait|0|0|0||lettre@veepee.example", "desinscription|manuel|echec|0|0|0|refus|lettre@refus.example")
	verifier("desinscriptions")

	// 7. Lien visite : un echec (site injoignable), puis la page servie.
	if r := a.OuvrirLienLettreOutlook(cv.ID, "lettre@films.example"); r.OK || r.Code != "reseau" {
		t.Fatalf("visite en panne : %+v", r)
	}
	panne = false
	if r := a.OuvrirLienLettreOutlook(cv.ID, "lettre@films.example"); !r.OK {
		t.Fatalf("visite : %+v", r)
	}
	// Pas de lien a visiter : pas de ligne.
	if r := a.OuvrirLienLettreOutlook(cv.ID, "julien@gmail.example"); r.OK || r.Code != "change" {
		t.Fatalf("visite sans lien : %+v", r)
	}
	want = append(want, "lien|manuel|echec|0|0|0|reseau|lettre@films.example", "lien|manuel|fait|0|0|0||lettre@films.example")
	verifier("liens visites")

	// 8. Deblocage : note une fois ; debloquer quelqu'un qui ne l'est pas ne
	// laisse rien.
	if err := a.DebloquerExpediteurOutlook(cv.ID, " Lettre@Veepee.example "); err != nil {
		t.Fatal(err)
	}
	if err := a.DebloquerExpediteurOutlook(cv.ID, "lettre@veepee.example"); err != nil {
		t.Fatal(err)
	}
	want = append(want, "debloque|manuel|fait|0|0|0||lettre@veepee.example")
	verifier("deblocage")

	// Totaux : les deux vidages, et eux seuls.
	v, err := a.Historique()
	if err != nil || v.Total != len(want) || v.Supprimes != 5 || v.Liberes != 800+710 {
		t.Fatalf("totaux : %d lignes, %d supprimes, %d octets (%v)", v.Total, v.Supprimes, v.Liberes, err)
	}
	if len(v.Comptes) != 1 || v.Comptes[0] != (CompteHistorique{ID: cv.ID, Nom: "Histo"}) {
		t.Fatalf("comptes de l'historique : %+v", v.Comptes)
	}
	// Le compte renomme : ses lignes portent son nom actuel.
	if _, err := comptes.Modifier(func(r *comptes.Registre) error {
		c, _ := r.Compte(cv.ID)
		c.Nom = "Renomme"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if v, err = a.Historique(); err != nil || v.Lignes[0].Nom != "Renomme" || v.Comptes[0].Nom != "Renomme" {
		t.Fatalf("nom actuel du compte : %+v %v", v.Comptes, err)
	}
	// Une ligne d'un compte disparu garde le nom note ; la suppression du
	// compte emporte ses lignes a lui, pas celles des autres.
	if err := historique.Ajouter(historique.Entree{Date: 5, Compte: "ancien", Nom: "Parti", Action: historique.Corbeille, Issue: historique.Fait, Nombre: 1}); err != nil {
		t.Fatal(err)
	}
	if v, err = a.Historique(); err != nil || v.Total != len(want)+1 || len(v.Comptes) != 2 || v.Comptes[1] != (CompteHistorique{ID: "ancien", Nom: "Parti"}) {
		t.Fatalf("compte disparu : %+v %v", v.Comptes, err)
	}
	if err := a.SupprimerCompte(cv.ID); err != nil {
		t.Fatal(err)
	}
	supprime = true
	if v, err = a.Historique(); err != nil || v.Total != 1 || v.Lignes[0].Compte != "ancien" || v.Supprimes != 0 || v.Liberes != 0 {
		t.Fatalf("apres suppression du compte : %+v %v", v, err)
	}
}

// La mise a la corbeille d'un compte Gmail est notee elle aussi.
func TestHistoriqueGmail(t *testing.T) {
	registreAPart(t)
	a := NewApp()
	jour := time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC)
	b := &imaptest.Boite{UIDValidity: 1, Messages: []imaptest.Message{
		{UID: 1, Taille: 100, Date: jour, De: "a@b.example", Objet: "un", GmMsgID: 11},
		{UID: 2, Taille: 200, Date: jour, De: "a@b.example", Objet: "deux", GmMsgID: 12},
	}}
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) { return b.Connecter(t), nil }
	fins := make(chan FinSynchro, 8)
	a.emettre = func(nom string, d any) {
		if x, ok := d.(FinSynchro); ok && (nom == EvTerminee || nom == EvErreur) {
			fins <- x
		}
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Gmail", Adresse: "historique-gmail@example.invalid", MotDePasse: "x"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case x := <-fins:
		if x.Code != "" {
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
	idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille"})
	if err != nil || len(idx.UIDs) != 2 {
		t.Fatalf("liste : %+v %v", idx, err)
	}
	if _, err := a.EnvoyerPurgatoire(cv.ID, idx.UIDs); err != nil {
		t.Fatal(err)
	}
	if r := a.MettreALaCorbeille(cv.ID, 5); r.Code != "ecart" {
		t.Fatalf("ecart : %+v", r)
	}
	r := a.MettreALaCorbeille(cv.ID, 2)
	if r.Code != "" || r.Deplaces != 2 {
		t.Fatalf("mise a la corbeille : %+v", r)
	}
	v, err := a.Historique()
	if err != nil || len(v.Lignes) != 1 || resume(v.Lignes[0]) != "corbeille|manuel|fait|2|300|0||" || v.Lignes[0].Compte != cv.ID || v.Lignes[0].Nom != "Gmail" {
		t.Fatalf("historique : %+v %v", v.Lignes, err)
	}
	// Une mise a la corbeille n'est pas une suppression definitive.
	if v.Supprimes != 0 || v.Liberes != 0 {
		t.Fatalf("totaux : %d %d", v.Supprimes, v.Liberes)
	}
}

// Le journal des blocages d'avant l'historique y est recopie une fois, du
// plus ancien au plus recent ; un second passage ne double rien.
func TestReprendreHistorique(t *testing.T) {
	registreAPart(t)
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	o := &imaptest.Outlook{Adresse: "reprise@hotmail.example", Jeton: "ACCES-1", Dossiers: []imaptest.DossierOutlook{
		{Nom: "Inbox", Attributs: `\HasNoChildren`, UIDValidity: 51},
		{Nom: "Junk", Attributs: `\HasNoChildren \Junk`, UIDValidity: 52},
	}}
	a := appMicrosoft(t, f, o)
	a.emettre = func(string, any) {}
	a.DemarrerConnexionMicrosoft("reprise@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Reprise", Adresse: "reprise@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	c, err := a.lecteur(cv.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Des dates recentes : plus vieilles que la duree de conservation, les
	// lignes reprises seraient elaguees aussitot.
	debut := time.Now().AddDate(0, 0, -30).Truncate(time.Second)
	jour := func(n int) time.Time { return debut.AddDate(0, 0, n) }
	if err := c.NoterBlocages(jour(1), map[string]int{"lettre@veepee.example": 3}); err != nil {
		t.Fatal(err)
	}
	if err := c.NoterBlocages(jour(5), map[string]int{"": 2}); err != nil {
		t.Fatal(err)
	}
	// Une action deja notee par la nouvelle version : elle reste.
	a.noter(historique.Entree{Compte: cv.ID, Action: historique.Bloque, Mode: historique.Manuel, Issue: historique.Fait, Qui: "x@y.example"})

	a.reprendreHistorique()
	lire := func() []string {
		t.Helper()
		l, err := historique.Lire()
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, len(l))
		for i, e := range l {
			out[i] = fmt.Sprintf("%d|%s|%s", e.Date, e.Nom, resume(e))
		}
		return out
	}
	got := lire()
	want := []string{
		got[0], // l'action du jour, la plus recente
		fmt.Sprintf("%d|Reprise|blocage_deplace||fait|2|0|0||", jour(5).Unix()),
		fmt.Sprintf("%d|Reprise|blocage_deplace||fait|3|0|0||lettre@veepee.example", jour(1).Unix()),
	}
	if len(got) != 3 || !slices.Equal(got, want) || resume(mustLire(t)[0]) != "bloque|manuel|fait|0|0|0||x@y.example" {
		t.Fatalf("reprise : %q", got)
	}
	// Chaque ligne garde le nom du compte au moment de l'action.
	if nom := mustLire(t)[0].Nom; nom != "Reprise" {
		t.Fatalf("nom du compte note avec l'action : %q", nom)
	}
	if r, err := comptes.Lire(); err != nil || !r.HistoriqueRepris {
		t.Fatalf("reprise non marquee : %+v %v", r, err)
	}
	// Second passage (prochain demarrage) : rien de plus.
	a.reprendreHistorique()
	a.entretenirHistorique()
	if again := lire(); !slices.Equal(again, got) {
		t.Fatalf("la reprise s'est faite deux fois : %q", again)
	}
}

func mustLire(t *testing.T) []historique.Entree {
	t.Helper()
	l, err := historique.Lire()
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// Les reglages : enregistres, ramenes a leurs bornes, rendus avec l'etat, et
// suivis par ce qu'ils reglent (frequence de la synchro automatique, seuil des
// expediteurs bloques, conservation de l'historique).
func TestReglages(t *testing.T) {
	registreAPart(t)
	a := NewApp()
	a.emettre = func(string, any) {}
	defauts := comptes.Reglages{PeriodeSynchro: 60, PlafondBlocage: 100, LettresMax: 100, HistoriqueJours: 365}
	if e := a.Etat(); e.Reglages != defauts {
		t.Fatalf("reglages par defaut : %+v", e.Reglages)
	}
	voulu := comptes.Reglages{PeriodeSynchro: 180, PlafondBlocage: 25, LettresMax: 200, HistoriqueJours: 90, Theme: comptes.ThemeSombre, Daltonien: true}
	if got, err := a.DefinirReglages(voulu); err != nil || got != voulu {
		t.Fatalf("reglages enregistres : %+v %v", got, err)
	}
	if e := a.Etat(); e.Reglages != voulu {
		t.Fatalf("reglages relus : %+v", e.Reglages)
	}
	if r, err := comptes.Lire(); err != nil || r.Reglages != voulu {
		t.Fatalf("registre : %+v %v", r.Reglages, err)
	}
	// Hors bornes : les defauts, et c'est ce qui est rendu et garde.
	hors := comptes.Reglages{PeriodeSynchro: 1, PlafondBlocage: 5000, LettresMax: 100000, HistoriqueJours: 2, Theme: "autre"}
	if got, err := a.DefinirReglages(hors); err != nil || got != defauts {
		t.Fatalf("reglages hors bornes : %+v %v", got, err)
	}
	if r, _ := comptes.Lire(); r.Reglages != defauts {
		t.Fatalf("registre apres des valeurs hors bornes : %+v", r.Reglages)
	}
	// Les autres donnees du registre ne bougent pas.
	if err := a.DefinirLangue("en"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DefinirReglages(voulu); err != nil {
		t.Fatal(err)
	}
	if e := a.Etat(); e.Langue != "en" || !e.SynchroAuto {
		t.Fatalf("etat apres reglages : %+v", e)
	}

	// Conservation : raccourcir la duree elague tout de suite.
	maintenant := time.Now()
	for _, jours := range []int{1, 100, 200, 400} {
		if err := historique.Ajouter(historique.Entree{Date: maintenant.AddDate(0, 0, -jours).Unix(), Compte: "c", Action: historique.Corbeille, Issue: historique.Fait, Nombre: jours}); err != nil {
			t.Fatal(err)
		}
	}
	ages := func() []int {
		t.Helper()
		var out []int
		for _, e := range mustLire(t) {
			out = append(out, e.Nombre)
		}
		return out
	}
	toujours := voulu
	toujours.HistoriqueJours = comptes.HistoriqueToujours
	if _, err := a.DefinirReglages(toujours); err != nil || !slices.Equal(ages(), []int{1, 100, 200, 400}) {
		t.Fatalf("conservation sans limite : %v %v", ages(), err)
	}
	if v, err := a.Historique(); err != nil || v.Conservation != comptes.HistoriqueToujours {
		t.Fatalf("conservation annoncee : %+v %v", v.Conservation, err)
	}
	unAn := voulu
	unAn.HistoriqueJours = 365
	if _, err := a.DefinirReglages(unAn); err != nil || !slices.Equal(ages(), []int{1, 100, 200}) {
		t.Fatalf("conservation d'un an : %v %v", ages(), err)
	}
	if _, err := a.DefinirReglages(voulu); err != nil || !slices.Equal(ages(), []int{1}) {
		t.Fatalf("conservation de trois mois : %v %v", ages(), err)
	}
}

// La frequence reglee de la synchro automatique est suivie.
func TestReglagePeriodeSynchro(t *testing.T) {
	registreAPart(t)
	a := NewApp()
	b := &imaptest.Boite{UIDValidity: 1, Messages: []imaptest.Message{{UID: 1, Taille: 10, Date: time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC), De: "a@b.example", Objet: "un"}}}
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) { return b.Connecter(t), nil }
	fins := make(chan FinSynchro, 16)
	a.emettre = func(nom string, d any) {
		if x, ok := d.(FinSynchro); ok && (nom == EvTerminee || nom == EvErreur) {
			fins <- x
		}
	}
	attendre := func() {
		t.Helper()
		select {
		case x := <-fins:
			for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(x.Compte); time.Sleep(time.Millisecond) {
				if time.Now().After(limite) {
					t.Fatal("la synchro terminee reste en cours")
				}
			}
		case <-time.After(10 * time.Second):
			t.Fatal("la synchro ne se termine pas")
		}
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Periode", Adresse: "periode@example.invalid", MotDePasse: "x"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	attendre()
	base := time.Now()
	lancee := func(dans time.Duration) bool {
		t.Helper()
		l := a.passeSynchroAuto(base.Add(dans))
		if len(l) == 1 {
			attendre()
		}
		return len(l) == 1
	}
	// Toutes les 30 minutes : pas a 29, oui a 31.
	if _, err := a.DefinirReglages(comptes.Reglages{PeriodeSynchro: 30}); err != nil {
		t.Fatal(err)
	}
	if lancee(29 * time.Minute) {
		t.Fatal("synchro lancee avant les 30 minutes reglees")
	}
	if !lancee(31 * time.Minute) {
		t.Fatal("synchro non lancee apres les 30 minutes reglees")
	}
	// Toutes les 3 heures : la suivante n'est due que 3 h apres ce lancement.
	if _, err := a.DefinirReglages(comptes.Reglages{PeriodeSynchro: 180}); err != nil {
		t.Fatal(err)
	}
	if lancee(31*time.Minute + 179*time.Minute) {
		t.Fatal("synchro lancee avant les 3 heures reglees")
	}
	if !lancee(31*time.Minute + 181*time.Minute) {
		t.Fatal("synchro non lancee apres les 3 heures reglees")
	}
}

// Le seuil regle des expediteurs bloques est suivi : au-dela, rien ne part
// sans confirmation ; juste au seuil, cela part. La confirmation est notee
// comme une action de la personne.
func TestReglagePlafondBlocage(t *testing.T) {
	registreAPart(t)
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	o := &imaptest.Outlook{Adresse: "seuil@hotmail.example", Jeton: "ACCES-1", Dossiers: []imaptest.DossierOutlook{
		{Nom: "Inbox", Attributs: `\HasNoChildren`, UIDValidity: 61, Contenu: []imaptest.Message{
			{UID: 1, Taille: 10, Date: time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC), De: "Veepee <lettre@veepee.example>", Objet: "ancienne"},
		}},
		{Nom: "Junk", Attributs: `\HasNoChildren \Junk`, UIDValidity: 62},
	}}
	a := appMicrosoft(t, f, o)
	finSynchro := make(chan FinSynchro, 16)
	finBlocages := make(chan ResultatBlocages, 16)
	a.emettre = func(nom string, d any) {
		switch x := d.(type) {
		case FinSynchro:
			if nom == EvTerminee || nom == EvErreur {
				finSynchro <- x
			}
		case ResultatBlocages:
			finBlocages <- x
		}
	}
	a.DemarrerConnexionMicrosoft("seuil@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Seuil", Adresse: "seuil@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	synchroFinie := func() {
		t.Helper()
		select {
		case x := <-finSynchro:
			if x.Code != "" {
				t.Fatalf("synchro : %+v", x)
			}
			for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(cv.ID); time.Sleep(time.Millisecond) {
				if time.Now().After(limite) {
					t.Fatal("la synchro terminee reste en cours")
				}
			}
		case <-time.After(10 * time.Second):
			t.Fatal("la synchro ne se termine pas")
		}
	}
	blocages := func() ResultatBlocages {
		t.Helper()
		select {
		case x := <-finBlocages:
			return x
		case <-time.After(10 * time.Second):
			t.Fatal("les blocages ne sont pas appliques")
			return ResultatBlocages{}
		}
	}
	prochain := uint32(100)
	arrivent := func(n int) {
		o.Modifier(func(o *imaptest.Outlook) {
			d := o.Dossier("Inbox")
			for i := 0; i < n; i++ {
				prochain++
				d.Contenu = append(d.Contenu, imaptest.Message{UID: prochain, Taille: 10, Date: time.Now().Add(time.Minute), De: "Veepee <lettre@veepee.example>", Objet: fmt.Sprintf("vente %d", prochain)})
			}
		})
	}
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	synchroFinie()
	if _, err := a.DefinirReglages(comptes.Reglages{PlafondBlocage: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.BloquerExpediteursOutlook(cv.ID, []string{"lettre@veepee.example"}); err != nil {
		t.Fatal(err)
	}
	if e, err := a.BlocagesOutlook(cv.ID); err != nil || e.Plafond != 10 || e.EnAttente != 0 {
		t.Fatalf("seuil annonce : %+v %v", e, err)
	}
	// Juste au seuil : cela part.
	arrivent(10)
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	synchroFinie()
	if r := blocages(); r.Deplaces != 10 || r.EnAttente != 0 {
		t.Fatalf("juste au seuil regle : %+v", r)
	}
	synchroFinie()
	// Un de plus : rien ne part, et l'ecran l'annonce.
	arrivent(11)
	o.OublierCommandes()
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	synchroFinie()
	if r := blocages(); r.Deplaces != 0 || r.EnAttente != 11 || len(o.Ecritures()) != 0 {
		t.Fatalf("au-dela du seuil regle : %+v, ecritures %v", r, o.Ecritures())
	}
	if e, err := a.BlocagesOutlook(cv.ID); err != nil || e.EnAttente != 11 || e.Plafond != 10 {
		t.Fatalf("en attente : %+v %v", e, err)
	}
	// Confirme a l'ecran : cela part, et c'est note comme tel.
	if r := a.AppliquerBlocagesOutlook(cv.ID); r.Deplaces != 11 {
		t.Fatalf("application confirmee : %+v", r)
	}
	blocages()
	synchroFinie()
	l := mustLire(t)
	if resume(l[0]) != "blocage_deplace|manuel|fait|11|110|0||lettre@veepee.example" || resume(l[1]) != "blocage_deplace|auto|fait|10|100|0||lettre@veepee.example" {
		t.Fatalf("historique : %s / %s", resume(l[0]), resume(l[1]))
	}
}

// Le nombre regle d'expediteurs de l'ecran Newsletters est suivi, a l'ecran
// comme a l'analyse.
func TestReglageLettresMax(t *testing.T) {
	registreAPart(t)
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	var msgs []imaptest.Message
	for i := 0; i < 60; i++ {
		msgs = append(msgs, imaptest.Message{UID: uint32(i + 1), Taille: int64(100 + i), Date: time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC), De: fmt.Sprintf("lettre%02d@pub.example", i), Objet: fmt.Sprintf("pub %d", i)})
	}
	o := &imaptest.Outlook{Adresse: "nombre@hotmail.example", Jeton: "ACCES-1", Dossiers: []imaptest.DossierOutlook{
		{Nom: "Inbox", Attributs: `\HasNoChildren`, UIDValidity: 71, Contenu: msgs},
	}}
	a := appMicrosoft(t, f, o)
	fin := make(chan FinSynchro, 4)
	a.emettre = func(nom string, d any) {
		if x, ok := d.(FinSynchro); ok && (nom == EvTerminee || nom == EvErreur) {
			fin <- x
		}
	}
	a.DemarrerConnexionMicrosoft("nombre@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Nombre", Adresse: "nombre@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case x := <-fin:
		if x.Code != "" {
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
	// Par defaut : tous (moins de 100).
	if e, err := a.LettresOutlook(cv.ID); err != nil || len(e.Lignes) != 60 {
		t.Fatalf("par defaut : %d lignes (%v)", len(e.Lignes), err)
	}
	if _, err := a.DefinirReglages(comptes.Reglages{LettresMax: 50}); err != nil {
		t.Fatal(err)
	}
	if e, err := a.LettresOutlook(cv.ID); err != nil || len(e.Lignes) != 50 {
		t.Fatalf("regle a 50 : %d lignes (%v)", len(e.Lignes), err)
	}
	if an := a.AnalyserLettresOutlook(cv.ID); !an.OK || an.Lus != 50 {
		t.Fatalf("analyse reglee a 50 : %+v", an)
	}
}
