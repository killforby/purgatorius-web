package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/synchro"
)

// Mise a la corbeille dossier par dossier puis vidage de la corbeille d'un
// compte Microsoft, de bout en bout : apercu, ecriture, evenements, synchro
// de rattrapage, etat de la carte et du Purgatoire.
func TestCorbeilleEtVidageMicrosoft(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	j := func(jour int) time.Time { return time.Date(2024, 5, jour, 8, 0, 0, 0, time.UTC) }
	o := &imaptest.Outlook{
		Adresse: "corbeille@hotmail.example", Jeton: "ACCES-1",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 21, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: j(1), De: "a@x.example", Objet: "un"},
				{UID: 2, Taille: 2000, Date: j(2), Lu: true, De: "b@y.example", Objet: "deux"},
			}},
			{Nom: "Sent", Attributs: `\HasNoChildren \Sent`, UIDValidity: 22, Contenu: []imaptest.Message{
				{UID: 1, Taille: 300, Date: j(3), Lu: true, De: "corbeille@hotmail.example", A: "a@x.example", Objet: "trois"},
			}},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, UIDValidity: 23, Contenu: []imaptest.Message{
				{UID: 5, Taille: 400, Date: j(4), De: "pub@z.example", Objet: "quatre"},
			}},
			{Nom: "Outbox", Attributs: `\HasNoChildren`, UIDValidity: 24, Contenu: []imaptest.Message{
				{UID: 1, Taille: 50, Date: j(5), De: "corbeille@hotmail.example", Objet: "cinq"},
			}},
		},
	}
	a := appMicrosoft(t, f, o)
	finSynchro := make(chan FinSynchro, 8)
	finCorbeille := make(chan FinCorbeille, 8)
	etapes := make(chan string, 64)
	a.emettre = func(nom string, d any) {
		switch x := d.(type) {
		case FinSynchro:
			if nom == EvTerminee || nom == EvErreur {
				finSynchro <- x
			}
		case FinCorbeille:
			finCorbeille <- x
		case ProgressionCorbeille:
			select {
			case etapes <- x.Etape:
			default:
			}
		}
	}
	a.DemarrerConnexionMicrosoft("corbeille@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Corbeille", Adresse: "corbeille@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.fermerLecteur(cv.ID) })
	// synchroFinie : fin d'une synchro (lancee ici ou par une ecriture), et
	// son retrait des synchros en cours.
	synchroFinie := func() FinSynchro {
		t.Helper()
		select {
		case x := <-finSynchro:
			for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(cv.ID); {
				if time.Now().After(limite) {
					t.Fatal("la synchro terminee reste en cours")
				}
				time.Sleep(time.Millisecond)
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
	etapesVues := func() []string {
		var out []string
		for {
			select {
			case e := <-etapes:
				if len(out) == 0 || out[len(out)-1] != e {
					out = append(out, e)
				}
			default:
				return out
			}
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
	envoyer := func(dossier string) {
		t.Helper()
		idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Chemin: []cache.Filtre{{Axe: "dossier", Valeur: dossier}}, Tri: "taille"})
		if err != nil || len(idx.UIDs) == 0 {
			t.Fatalf("liste de %s : %+v %v", dossier, idx, err)
		}
		if _, err := a.EnvoyerPurgatoire(cv.ID, idx.UIDs[:1]); err != nil {
			t.Fatal(err)
		}
	}
	nbServeur := func(nom string) int {
		n := 0
		o.Modifier(func(o *imaptest.Outlook) { n = len(o.Dossier(nom).Contenu) })
		return n
	}

	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := synchroFinie(); x.Code != "" || x.Lus != 5 {
		t.Fatalf("synchro : %+v", x)
	}
	// Au Purgatoire : un message de la boite de reception (« un », le premier
	// de la liste), le message envoye, celui de la corbeille, celui de la
	// boite d'envoi.
	for _, d := range []string{"Inbox", "Sent", "Deleted", "Outbox"} {
		envoyer(d)
	}

	// Apercu : une ligne par dossier, la corbeille et la boite d'envoi non
	// deplacables ; contenu de la corbeille.
	ap, err := a.ApercuCorbeilleOutlook(cv.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []LigneCorbeilleMS{
		{"Deleted", "corbeille", 1, 400, false},
		{"Inbox", "reception", 1, 1000, true},
		{"Outbox", "sortie", 1, 50, false},
		{"Sent", "envoyes", 1, 300, true},
	}
	if !slices.Equal(ap.Lignes, want) || ap.CorbeilleNombre != 1 || ap.CorbeilleTaille != 400 {
		t.Fatalf("apercu : %+v", ap)
	}

	// Nombre attendu faux : rien ne part.
	o.OublierCommandes()
	if r := a.MettreALaCorbeilleOutlook(cv.ID, []string{"Inbox"}, 2); r.Code != "ecart" || len(o.Ecritures()) != 0 {
		t.Fatalf("ecart : %+v, ecritures %v", r, o.Ecritures())
	}
	if x := finEcriture(); x.Vidage || x.Resultat.Code != "ecart" {
		t.Errorf("fin apres ecart : %+v", x)
	}
	// La mise a la corbeille de Gmail (tout le Purgatoire, sans choix) reste
	// refusee pour ce compte.
	if r := a.MettreALaCorbeille(cv.ID, 4); r.Code == "" || len(o.Ecritures()) != 0 {
		t.Fatalf("mise a la corbeille sans choix acceptee : %+v", r)
	}
	finEcriture()
	etapesVues()

	// Seule la boite de reception est cochee. La corbeille et la boite
	// d'envoi, meme nommees, ne comptent pas.
	r := a.MettreALaCorbeilleOutlook(cv.ID, []string{"Inbox", "Deleted", "Outbox"}, 1)
	if r.Code != "" || r.Deplaces != 1 || r.Taille != 1000 {
		t.Fatalf("mise a la corbeille : %+v", r)
	}
	if x := finEcriture(); x.Vidage || x.Compte != cv.ID || x.Resultat.Deplaces != 1 {
		t.Errorf("fin de la mise a la corbeille : %+v", x)
	}
	if got := etapesVues(); !slices.Equal(got, []string{synchro.CorbeilleVerification, synchro.CorbeilleDeplacement}) {
		t.Errorf("etapes : %v", got)
	}
	if want := []string{`UID MOVE 1 "Deleted"`}; !slices.Equal(o.Ecritures(), want) {
		t.Errorf("ecritures : %v", o.Ecritures())
	}
	// La synchro de rattrapage part toute seule : le message est retrouve
	// dans la corbeille.
	if x := synchroFinie(); x.Code != "" || x.Lus != 1 {
		t.Fatalf("synchro apres corbeille : %+v", x)
	}
	if got := parDossier(); got["Inbox"] != 1 || got["Deleted"] != 1 {
		// « quatre » (corbeille) est au Purgatoire, donc hors de la carte ;
		// « un », arrive a la corbeille, n'est plus au Purgatoire.
		t.Errorf("carte : %v", got)
	}
	if e, _ := a.EtatPurgatoire(cv.ID); e.Nombre != 3 || e.TotalNombre != 5 {
		t.Errorf("purgatoire : %+v", e)
	}
	ap, _ = a.ApercuCorbeilleOutlook(cv.ID)
	if ap.CorbeilleNombre != 2 || ap.CorbeilleTaille != 1400 {
		t.Errorf("corbeille apres deplacement : %+v", ap)
	}

	// Vidage : jamais sans le nombre confirme, ni avec un nombre faux.
	o.OublierCommandes()
	if r := a.ViderCorbeilleOutlook(cv.ID, 0); r.Code != "ecart" {
		t.Errorf("vidage sans nombre : %+v", r)
	}
	if r := a.ViderCorbeilleOutlook(cv.ID, 5); r.Code != "ecart" {
		t.Errorf("vidage avec un nombre faux : %+v", r)
	}
	if x := finEcriture(); !x.Vidage || x.Resultat.Code != "ecart" {
		t.Errorf("fin apres ecart de vidage : %+v", x)
	}
	if len(o.Ecritures()) != 0 || nbServeur("Deleted") != 2 {
		t.Fatalf("la corbeille a ete touchee : %v", o.Ecritures())
	}
	etapesVues()

	r = a.ViderCorbeilleOutlook(cv.ID, 2)
	if r.Code != "" || r.Deplaces != 2 || r.Taille != 1400 {
		t.Fatalf("vidage : %+v", r)
	}
	if x := finEcriture(); !x.Vidage || x.Resultat.Deplaces != 2 {
		t.Errorf("fin du vidage : %+v", x)
	}
	if got := etapesVues(); !slices.Equal(got, []string{synchro.CorbeilleVerification, synchro.CorbeilleSuppression}) {
		t.Errorf("etapes du vidage : %v", got)
	}
	for _, cmd := range o.Ecritures() {
		if !strings.HasPrefix(cmd, "UID STORE ") && !strings.HasPrefix(cmd, "UID EXPUNGE ") {
			t.Errorf("ecriture inattendue pendant le vidage : %s", cmd)
		}
	}
	if x := synchroFinie(); x.Code != "" {
		t.Fatalf("synchro apres vidage : %+v", x)
	}
	// Serveur : la corbeille est vide, le reste est intact.
	if nbServeur("Deleted") != 0 || nbServeur("Inbox") != 1 || nbServeur("Sent") != 1 || nbServeur("Outbox") != 1 {
		t.Errorf("boite apres vidage : corbeille %d, reception %d, envoyes %d, envoi %d", nbServeur("Deleted"), nbServeur("Inbox"), nbServeur("Sent"), nbServeur("Outbox"))
	}
	// Cache : trois messages restent, dont deux au Purgatoire (envoyes,
	// boite d'envoi) ; la corbeille est vide.
	if e, _ := a.EtatPurgatoire(cv.ID); e.Nombre != 2 || e.TotalNombre != 3 {
		t.Errorf("purgatoire apres vidage : %+v", e)
	}
	ap, _ = a.ApercuCorbeilleOutlook(cv.ID)
	if ap.CorbeilleNombre != 0 || len(ap.Lignes) != 2 {
		t.Errorf("apercu apres vidage : %+v", ap)
	}
	if err := a.SupprimerCompte(cv.ID); err != nil {
		t.Fatal(err)
	}
}
