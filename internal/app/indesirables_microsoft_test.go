package app

import (
	"context"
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

// Vider le courrier indesirable d'un compte Microsoft, de bout en bout :
// apercu (nombre, taille, plus gros expediteurs), nombre confirme, ecriture,
// evenements, synchro de rattrapage, etat de la carte et du Purgatoire. La
// corbeille et le reste de la boite ne bougent pas.
func TestViderIndesirablesMicrosoft(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	j := func(jour int) time.Time { return time.Date(2024, 5, jour, 8, 0, 0, 0, time.UTC) }
	spam := []imaptest.Message{
		{UID: 1, Taille: 100, Date: j(1), De: "Loto <loto@spam.example>", Objet: "gagnant 1"},
		{UID: 2, Taille: 200, Date: j(2), De: "Loto <loto@spam.example>", Objet: "gagnant 2"},
		{UID: 3, Taille: 300, Date: j(3), De: "Veepee <lettre@veepee.example>", Objet: "vente bloquee"},
	}
	// Assez d'expediteurs pour depasser la liste montree a l'ecran.
	for i := 0; i < expediteursVidage; i++ {
		spam = append(spam, imaptest.Message{UID: uint32(10 + i), Taille: 10, Date: j(4), De: "pub" + string(rune('a'+i)) + "@divers.example", Objet: "pub " + string(rune('a'+i))})
	}
	o := &imaptest.Outlook{
		Adresse: "vidage@hotmail.example", Jeton: "ACCES-1",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 31, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: j(1), De: "a@x.example", Objet: "un"},
				{UID: 2, Taille: 2000, Date: j(2), Lu: true, De: "Loto <loto@spam.example>", Objet: "gagnant garde"},
			}},
			{Nom: "Junk", Attributs: `\HasChildren \Junk`, UIDValidity: 32, Contenu: spam},
			{Nom: "Junk/Vieux", Attributs: `\HasNoChildren`, UIDValidity: 33, Contenu: []imaptest.Message{
				{UID: 1, Taille: 50, Date: j(1), Lu: true, De: "loto@spam.example", Objet: "ancien gagnant"},
			}},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, UIDValidity: 34, Contenu: []imaptest.Message{
				{UID: 5, Taille: 400, Date: j(4), De: "loto@spam.example", Objet: "gagnant jete"},
			}},
		},
	}
	total := len(spam) + 1
	taille := int64(100 + 200 + 300 + 10*expediteursVidage + 50)
	a := appMicrosoft(t, f, o)
	finSynchro := make(chan FinSynchro, 8)
	finCorbeille := make(chan FinCorbeille, 8)
	var mu sync.Mutex
	var avancements []ProgressionCorbeille
	a.emettre = func(nom string, d any) {
		switch x := d.(type) {
		case FinSynchro:
			if nom == EvTerminee || nom == EvErreur {
				finSynchro <- x
			}
		case FinCorbeille:
			finCorbeille <- x
		case ProgressionCorbeille:
			mu.Lock()
			avancements = append(avancements, x)
			mu.Unlock()
		}
	}
	a.DemarrerConnexionMicrosoft("vidage@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Vidage", Adresse: "vidage@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	synchroFinie := func() FinSynchro {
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
	finEcriture := func() FinCorbeille {
		t.Helper()
		select {
		case x := <-finCorbeille:
			return x
		case <-time.After(10 * time.Second):
			t.Fatal("pas d'evenement de fin d'ecriture")
			return FinCorbeille{}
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
	nbServeur := func(nom string) int {
		n := 0
		o.Modifier(func(o *imaptest.Outlook) { n = len(o.Dossier(nom).Contenu) })
		return n
	}

	// Avant la premiere synchro : rien a vider, et rien ne part.
	ap, err := a.ApercuVidageIndesirablesOutlook(cv.ID)
	if err != nil || ap.Nombre != 0 || ap.Taille != 0 || len(ap.Expediteurs) != 0 || ap.Autres != 0 {
		t.Fatalf("apercu avant synchro : %+v %v", ap, err)
	}
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := synchroFinie(); x.Code != "" || x.Lus != total+3 {
		t.Fatalf("synchro : %+v", x)
	}
	if _, err := a.BloquerExpediteursOutlook(cv.ID, []string{"lettre@veepee.example"}); err != nil {
		t.Fatal(err)
	}
	// Un message du courrier indesirable et un de la boite de reception au
	// Purgatoire.
	for _, d := range []string{"Junk", "Inbox"} {
		idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Chemin: []cache.Filtre{{Axe: "dossier", Valeur: d}}, Tri: "taille"})
		if err != nil || len(idx.UIDs) == 0 {
			t.Fatalf("liste de %s : %+v %v", d, idx, err)
		}
		if _, err := a.EnvoyerPurgatoire(cv.ID, idx.UIDs[:1]); err != nil {
			t.Fatal(err)
		}
	}

	// Apercu : tout le courrier indesirable, sous-dossier compris, et rien
	// d'autre ; les plus gros expediteurs d'abord, les bloques signales.
	if ap, err = a.ApercuVidageIndesirablesOutlook(cv.ID); err != nil {
		t.Fatal(err)
	}
	if ap.Nombre != total || ap.Taille != taille {
		t.Fatalf("apercu : %d messages, %d octets, attendu %d et %d", ap.Nombre, ap.Taille, total, taille)
	}
	if len(ap.Expediteurs) != expediteursVidage || ap.Autres != 2 {
		t.Fatalf("apercu : %d expediteurs montres, %d autres", len(ap.Expediteurs), ap.Autres)
	}
	if e := ap.Expediteurs[0]; e != (ExpediteurIndesirable{Adresse: "loto@spam.example", Nom: "Loto", Messages: 3, Taille: 350}) {
		t.Fatalf("premier expediteur : %+v", e)
	}
	if e := ap.Expediteurs[1]; e != (ExpediteurIndesirable{Adresse: "lettre@veepee.example", Nom: "Veepee", Messages: 1, Taille: 300, Bloque: true}) {
		t.Fatalf("deuxieme expediteur : %+v", e)
	}

	// Sans le nombre confirme, ou avec un nombre faux : rien n'est supprime.
	o.OublierCommandes()
	sessions := o.Sessions()
	if r := a.ViderIndesirablesOutlook(cv.ID, 0); r.Code != "ecart" || o.Sessions() != sessions {
		t.Fatalf("vidage sans nombre confirme : %+v", r)
	}
	if r := a.ViderIndesirablesOutlook(cv.ID, total-1); r.Code != "ecart" || len(o.Ecritures()) != 0 {
		t.Fatalf("ecart : %+v, ecritures %v", r, o.Ecritures())
	}
	if x := finEcriture(); x.Vidage || x.Action != actionVidageIndesirables || x.Resultat.Code != "ecart" {
		t.Errorf("fin apres ecart : %+v", x)
	}
	if nbServeur("Junk") != len(spam) || nbServeur("Junk/Vieux") != 1 {
		t.Fatal("un vidage refuse a supprime des messages")
	}

	// Vidage : tout ce que la synchro a vu au courrier indesirable est
	// supprime pour de bon, et seulement cela.
	mu.Lock()
	avancements = nil
	mu.Unlock()
	r := a.ViderIndesirablesOutlook(cv.ID, total)
	if r.Code != "" || r.Deplaces != total || r.Taille != taille || r.Absents+r.Ambigus+r.Refuses != 0 {
		t.Fatalf("vidage : %+v", r)
	}
	// La fin n'est pas celle d'un vidage de la corbeille, et l'avancement
	// dit de quelle ecriture il s'agit.
	if x := finEcriture(); x.Vidage || x.Action != actionVidageIndesirables || x.Compte != cv.ID || x.Resultat.Deplaces != total {
		t.Errorf("fin du vidage : %+v", x)
	}
	mu.Lock()
	var etapes []string
	for _, p := range avancements {
		if p.Action != actionVidageIndesirables || p.Compte != cv.ID {
			t.Errorf("avancement : %+v", p)
		}
		if len(etapes) == 0 || etapes[len(etapes)-1] != p.Etape {
			etapes = append(etapes, p.Etape)
		}
	}
	mu.Unlock()
	if !slices.Equal(etapes, []string{synchro.CorbeilleVerification, synchro.CorbeilleSuppression}) {
		t.Errorf("etapes : %v", etapes)
	}
	for _, e := range o.Ecritures() {
		if !strings.HasPrefix(e, "UID STORE ") && !strings.HasPrefix(e, "UID EXPUNGE ") {
			t.Errorf("ecriture inattendue : %s", e)
		}
	}
	for _, cmd := range o.Commandes() {
		if strings.HasPrefix(cmd, "SELECT ") && !strings.HasPrefix(cmd, `SELECT "Junk`) {
			t.Errorf("dossier hors courrier indesirable ouvert en ecriture : %s", cmd)
		}
	}
	if nbServeur("Junk") != 0 || nbServeur("Junk/Vieux") != 0 {
		t.Fatalf("courrier indesirable apres vidage : %d et %d messages", nbServeur("Junk"), nbServeur("Junk/Vieux"))
	}
	if nbServeur("Inbox") != 2 || nbServeur("Deleted") != 1 {
		t.Fatalf("le vidage a touche au reste : boite de reception %d, corbeille %d", nbServeur("Inbox"), nbServeur("Deleted"))
	}
	// La synchro de rattrapage part toute seule ; la carte ne montre plus le
	// courrier indesirable, le Purgatoire ne garde que le message de la
	// boite de reception.
	if x := synchroFinie(); x.Code != "" {
		t.Fatalf("synchro apres vidage : %+v", x)
	}
	if got := parDossier(); got["Junk"] != 0 || got["Junk/Vieux"] != 0 || got["Inbox"]+got["Deleted"] != 2 {
		t.Fatalf("carte apres vidage : %v", got)
	}
	if e, err := a.EtatPurgatoire(cv.ID); err != nil || e.Nombre != 1 {
		t.Fatalf("purgatoire apres vidage : %+v %v", e, err)
	}
	if ap, err = a.ApercuVidageIndesirablesOutlook(cv.ID); err != nil || ap.Nombre != 0 || len(ap.Expediteurs) != 0 {
		t.Fatalf("apercu apres vidage : %+v %v", ap, err)
	}
	// L'expediteur bloque le reste : vider le dossier ne debloque personne.
	if e, err := a.BlocagesOutlook(cv.ID); err != nil || len(e.Bloques) != 1 {
		t.Fatalf("bloques apres vidage : %+v %v", e, err)
	}

	// Le serveur ne designe plus de courrier indesirable : rien n'est
	// supprime, et l'erreur le dit.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("Junk")
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 90, Taille: 9, Date: j(9), De: "x@x.example", Objet: "nouveau"})
	})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := synchroFinie(); x.Code != "" {
		t.Fatalf("synchro : %+v", x)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Junk").Attributs = `\HasChildren` })
	o.OublierCommandes()
	if r = a.ViderIndesirablesOutlook(cv.ID, 1); r.Code != "indesirables_absent" || r.Deplaces != 0 || len(o.Ecritures()) != 0 {
		t.Fatalf("courrier indesirable absent : %+v, ecritures %v", r, o.Ecritures())
	}
	finEcriture()
	if nbServeur("Junk") != 1 {
		t.Fatal("message supprime alors que le serveur ne designe plus de courrier indesirable")
	}
}

// Un compte Gmail n'a pas de courrier indesirable a vider d'ici.
func TestViderIndesirablesRefuseGmail(t *testing.T) {
	a := NewApp()
	b := &imaptest.Boite{UIDValidity: 1, Messages: []imaptest.Message{{UID: 1, Taille: 10, Date: time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC), De: "a@b.example", Objet: "un"}}}
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) { return b.Connecter(t), nil }
	a.emettre = func(string, any) {}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "G", Adresse: "vidage-gmail@example.invalid", MotDePasse: "x"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	if _, err := a.ApercuVidageIndesirablesOutlook(cv.ID); err == nil {
		t.Fatal("apercu du vidage rendu pour un compte Gmail")
	}
	if r := a.ViderIndesirablesOutlook(cv.ID, 1); r.Code != synchro.ErreurAutre || r.Deplaces != 0 {
		t.Fatalf("vidage sur un compte Gmail : %+v", r)
	}
	if _, err := a.ApercuVidageIndesirablesOutlook("inconnu"); err == nil {
		t.Fatal("apercu du vidage rendu pour un compte inconnu")
	}
	if r := a.ViderIndesirablesOutlook("inconnu", 1); r.Code == "" || r.Deplaces != 0 {
		t.Fatalf("vidage sur un compte inconnu : %+v", r)
	}
}
