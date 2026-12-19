package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/synchro"
)

// Recherche par mots d'un compte Microsoft, de bout en bout : filtre rapide
// du cache, recherche dans le texte par le serveur (lecture seule,
// avancement, arret), resultats reunis dans toutes les requetes de la carte
// et dans l'envoi au Purgatoire, oubli.
func TestRechercheMicrosoft(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons}}
	jour := func(j int) time.Time { return time.Date(2024, 5, j, 8, 0, 0, 0, time.UTC) }
	texte := func(s string) imaptest.CorpsOutlook {
		return imaptest.CorpsOutlook{Structure: `("text" "plain" ("charset" "utf-8") NIL NIL "8bit" 10 1 NIL NIL NIL)`, Parties: map[string]string{"1": s}}
	}
	o := &imaptest.Outlook{
		Adresse: "recherche@hotmail.example", Jeton: "ACCES-1", RechercheSansAccents: true,
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 51, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: jour(1), De: "Free <facturation@free.example>", Objet: "Votre facture Freebox"},
				{UID: 2, Taille: 200, Date: jour(2), De: "Amazon <commandes@amazon.example>", Objet: "Votre commande"},
				{UID: 3, Taille: 30, Date: jour(3), De: "Julien <julien@gmail.example>", Objet: "Dimanche"},
			}, Corps: map[uint32]imaptest.CorpsOutlook{
				1: texte("Montant : 39,99 euros.\r\n"),
				2: texte("La facture de votre commande est jointe.\r\n"),
				3: texte("On se voit dimanche ? Réunion de famille.\r\n"),
			}},
			{Nom: "Sent", Attributs: `\HasNoChildren \Sent`, UIDValidity: 52, Contenu: []imaptest.Message{
				{UID: 1, Taille: 5, Date: jour(4), De: "recherche@hotmail.example", A: "julien@gmail.example", Objet: "Re: Dimanche"},
			}, Corps: map[uint32]imaptest.CorpsOutlook{1: texte("Je t'envoie la facture du restaurant.\r\n")}},
		},
	}
	a := appMicrosoft(t, f, o)
	fin := make(chan FinSynchro, 4)
	avancement := make(chan ProgressionRecherche, 64)
	a.emettre = func(nom string, d any) {
		switch x := d.(type) {
		case FinSynchro:
			if nom == EvTerminee || nom == EvErreur {
				fin <- x
			}
		case ProgressionRecherche:
			if nom == EvRecherche {
				avancement <- x
			}
		}
	}
	a.DemarrerConnexionMicrosoft("recherche@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Recherche", Adresse: "recherche@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	supprime := false
	t.Cleanup(func() {
		if !supprime {
			if err := a.SupprimerCompte(cv.ID); err != nil {
				t.Errorf("suppression du compte : %v", err)
			}
		}
	})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case x := <-fin:
		if x.Code != "" || x.Lus != 4 {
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
	// compte : ce que toutes les requetes de la carte retiennent, qui doivent
	// s'accorder.
	compte := func(recherche string, texteDemande bool) int {
		t.Helper()
		m := cache.Mots{Recherche: recherche, Texte: texteDemande}
		n, err := a.Carte(cv.ID, cache.RequeteCarte{Axes: []string{"dossier"}, Metrique: "nombre", Mots: m})
		if err != nil {
			t.Fatal(err)
		}
		d, err := a.DetailCarte(cv.ID, cache.RequeteDetail{Metrique: "nombre", Mots: m})
		if err != nil {
			t.Fatal(err)
		}
		idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Tri: "taille", Mots: m})
		if err != nil {
			t.Fatal(err)
		}
		ds, err := a.DossiersOutlook(cv.ID, "", "", m)
		if err != nil {
			t.Fatal(err)
		}
		parDossier := 0
		for _, l := range ds {
			parDossier += l.Nombre
		}
		if d.Nombre != n.Nombre || len(idx.UIDs) != n.Nombre || parDossier != n.Nombre {
			t.Fatalf("%q (texte %v) : carte %d, detail %d, liste %d, dossiers %d", recherche, texteDemande, n.Nombre, d.Nombre, len(idx.UIDs), parDossier)
		}
		return n.Nombre
	}

	// 1. Recherche rapide : l'objet et l'expediteur, rien du texte.
	if n := compte("facture", false); n != 1 {
		t.Fatalf("rapide : %d", n)
	}
	if n := compte("FACTUR", false); n != 1 { // facturation@free et « facture » : le meme message
		t.Fatalf("rapide, debut de mot : %d", n)
	}
	// Texte demande alors qu'aucune recherche dans le texte n'existe : rien de plus.
	if n := compte("facture", true); n != 1 {
		t.Fatalf("texte demande sans recherche : %d", n)
	}
	tot, err := a.TotauxRecherche(cv.ID, "", "", "facture", "")
	if err != nil || tot.RapideNombre != 1 || tot.Nombre != 1 || tot.RapideTaille != 1000 || tot.Texte {
		t.Fatalf("totaux avant : %+v %v", tot, err)
	}
	jetonsAvant := len(f.demandes)

	// 2. Recherche dans le texte : lecture seule, avancement, resultats.
	o.OublierCommandes()
	r := a.RechercherTexteOutlook(cv.ID, " Facture ")
	if !r.OK || r.Trouves != 2 || r.Dossiers != 2 || r.Ignores != 0 || r.SansAccents || r.Mots != "Facture" {
		t.Fatalf("recherche dans le texte : %+v", r)
	}
	o.VerifierLectureSeule(t)
	cmds := strings.Join(o.Commandes(), "|")
	if !strings.Contains(cmds, `EXAMINE "Inbox"|UID SEARCH BODY "Facture"`) || !strings.Contains(cmds, `EXAMINE "Sent"|UID SEARCH BODY "Facture"`) || strings.Contains(cmds, "FETCH") {
		t.Fatalf("commandes : %q", cmds)
	}
	var vus []ProgressionRecherche
	for len(avancement) > 0 {
		vus = append(vus, <-avancement)
	}
	if len(vus) != 3 || vus[0] != (ProgressionRecherche{Compte: cv.ID, Dossier: "Inbox", Faits: 0, Total: 2}) || vus[2].Faits != 2 {
		t.Fatalf("avancement : %+v", vus)
	}
	// Reunis a la recherche rapide, seulement si le front le demande et pour
	// les memes mots (casse et accents indifferents).
	if n := compte("facture", true); n != 3 {
		t.Fatalf("rapide + texte : %d", n)
	}
	if n := compte("FACTURE", true); n != 3 {
		t.Fatalf("memes mots, autre casse : %d", n)
	}
	if n := compte("facture", false); n != 1 {
		t.Fatalf("texte non demande : %d", n)
	}
	if n := compte("commande", true); n != 1 {
		t.Fatalf("autres mots : la selection ne doit pas servir : %d", n)
	}
	tot, err = a.TotauxRecherche(cv.ID, "", "", "facture", "")
	if err != nil || tot.RapideNombre != 1 || tot.Nombre != 3 || tot.Taille != 1205 || !tot.Texte {
		t.Fatalf("totaux apres : %+v %v", tot, err)
	}
	if tot, err = a.TotauxRecherche(cv.ID, "envoye", "", "facture", ""); err != nil || tot.RapideNombre != 0 || tot.Nombre != 1 || !tot.Texte {
		t.Fatalf("totaux, envoyes : %+v %v", tot, err)
	}
	if tot, err = a.TotauxRecherche(cv.ID, "", "", "commande", ""); err != nil || tot.Nombre != 1 || tot.Texte {
		t.Fatalf("totaux, autres mots : %+v %v", tot, err)
	}

	// 3. Envoi d'un bloc au Purgatoire sous recherche : ce qui est affiche,
	// messages trouves dans le texte compris, et rien d'autre.
	bloc := cache.RequeteBloc{Chemin: []cache.Filtre{{Axe: "dossier", Valeur: "Inbox"}}, Nombre: 2, Taille: 1200, Mots: cache.Mots{Recherche: "facture", Texte: true}}
	lot, err := a.EnvoyerBlocPurgatoire(cv.ID, bloc)
	if err != nil || lot.Ecart || lot.Nombre != 2 || lot.Taille != 1200 {
		t.Fatalf("envoi du bloc : %+v %v", lot, err)
	}
	if n := compte("", false); n != 2 {
		t.Fatalf("%d messages restent dans la carte, attendu 2 (Dimanche et sa reponse)", n)
	}
	if _, err := a.RetirerPurgatoire(cv.ID, lot.UIDs); err != nil {
		t.Fatal(err)
	}

	// 4. Mot accentue : Outlook ne cherche que de l'ASCII, signale ; le jeton
	// d'acces de la premiere recherche ressert.
	r = a.RechercherTexteOutlook(cv.ID, "Réunion")
	if !r.OK || r.Trouves != 1 || !r.SansAccents || r.Mots != "reunion" {
		t.Fatalf("mot accentue : %+v", r)
	}
	if n := len(f.demandes) - jetonsAvant; n != 1 {
		t.Fatalf("%d demandes de jeton pour deux recherches, attendu 1", n)
	}
	// La nouvelle recherche remplace la precedente.
	if n := compte("facture", true); n != 1 {
		t.Fatalf("ancienne recherche encore jointe : %d", n)
	}
	if n := compte("reunion", true); n != 1 {
		t.Fatalf("nouvelle recherche : %d", n)
	}
	if n := compte("reunion", false); n != 0 {
		t.Fatalf("rapide, mot du texte seulement : %d", n)
	}

	// Le jeton garde n'est plus accepte : un seul nouvel essai, jeton neuf.
	f.mu.Lock()
	f.jetons = []string{`{"access_token":"ACCES-2","refresh_token":"RAFRAICHIR-2","expires_in":3600}`}
	f.mu.Unlock()
	o.Modifier(func(o *imaptest.Outlook) { o.Jeton = "ACCES-2" })
	jetonsAvant = len(f.demandes)
	if r = a.RechercherTexteOutlook(cv.ID, "Réunion"); !r.OK || r.Trouves != 1 {
		t.Fatalf("recherche apres expiration du jeton : %+v", r)
	}
	if n := len(f.demandes) - jetonsAvant; n != 1 {
		t.Fatalf("%d demandes de jeton apres expiration, attendu 1", n)
	}

	// 5. Oubli : plus rien n'est joint.
	a.OublierRechercheTexte(cv.ID)
	if n := compte("reunion", true); n != 0 {
		t.Fatalf("apres oubli : %d", n)
	}
	if tot, _ = a.TotauxRecherche(cv.ID, "", "", "reunion", ""); tot.Texte {
		t.Fatalf("totaux apres oubli : %+v", tot)
	}
	a.OublierRechercheTexte(cv.ID) // sans effet la seconde fois

	// 6. Refus et echecs.
	if r = a.RechercherTexteOutlook(cv.ID, "   "); r.OK || r.Code != rechercheVide {
		t.Fatalf("recherche vide : %+v", r)
	}
	if r = a.RechercherTexteOutlook("inconnu", "facture"); r.OK || r.Code != synchro.ErreurAutre {
		t.Fatalf("compte inconnu : %+v", r)
	}
	if r = a.RechercherTexteOutlook(cv.ID, "привет"); r.OK || r.Code != rechercheImpossible {
		t.Fatalf("mot impossible : %+v", r)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 100 })
	if r = a.RechercherTexteOutlook(cv.ID, "facture"); r.OK || r.Code != erreurMSLimite {
		t.Fatalf("debit limite : %+v", r)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 0 })
	if n := compte("facture", true); n != 1 {
		t.Fatalf("recherche en echec jointe : %d", n)
	}
	a.mu.Lock()
	restes := len(a.recherches)
	a.mu.Unlock()
	if restes != 0 {
		t.Fatalf("%d recherches gardees apres des echecs", restes)
	}

	// 7. Arret demande pendant la recherche.
	bloque := make(chan struct{})
	connecter := a.connecterIMAP
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) {
		close(bloque)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	arretee := make(chan ResultatRechercheTexte, 1)
	go func() { arretee <- a.RechercherTexteOutlook(cv.ID, "facture") }()
	<-bloque
	a.OublierRechercheTexte(cv.ID)
	select {
	case r = <-arretee:
		if r.OK || r.Code != synchro.ErreurAnnulee {
			t.Fatalf("recherche arretee : %+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("la recherche ne s'arrete pas")
	}
	a.connecterIMAP = connecter
	if n := compte("facture", true); n != 1 {
		t.Fatalf("recherche arretee jointe : %d", n)
	}
	// Une recherche lancee pendant qu'une autre attend la remplace.
	bloque = make(chan struct{})
	appels := 0
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) {
		if appels++; appels == 1 {
			close(bloque)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return connecter(ctx)
	}
	go func() { arretee <- a.RechercherTexteOutlook(cv.ID, "commande") }()
	<-bloque
	if r = a.RechercherTexteOutlook(cv.ID, "facture"); !r.OK || r.Trouves != 2 {
		t.Fatalf("seconde recherche : %+v", r)
	}
	select {
	case r = <-arretee:
		if r.OK || r.Code != synchro.ErreurAnnulee {
			t.Fatalf("premiere recherche : %+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("la premiere recherche n'a pas ete remplacee")
	}
	a.connecterIMAP = connecter
	if n := compte("facture", true); n != 3 {
		t.Fatalf("resultats de la seconde recherche : %d", n)
	}
	if n := compte("commande", true); n != 1 {
		t.Fatalf("resultats de la recherche remplacee joints : %d", n)
	}

	// 8. Une recherche terminee, puis le compte part : rien n'est garde.
	if r = a.RechercherTexteOutlook(cv.ID, "facture"); !r.OK || r.Trouves != 2 {
		t.Fatalf("derniere recherche : %+v", r)
	}
	if err := a.SupprimerCompte(cv.ID); err != nil {
		t.Fatal(err)
	}
	supprime = true
	a.mu.Lock()
	restes = len(a.recherches)
	a.mu.Unlock()
	if restes != 0 {
		t.Fatalf("%d recherches gardees apres la suppression du compte", restes)
	}
}

// Compte Gmail vide : la recherche rapide filtre la carte, et la recherche
// dans le texte ne trouve rien sans rien demander au serveur.
func TestRechercheGmail(t *testing.T) {
	a := NewApp()
	b := &imaptest.Boite{UIDValidity: 1}
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) { return b.Connecter(t), nil }
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "G", Adresse: "recherche-gmail@example.invalid", MotDePasse: "x"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	if r := a.RechercherTexteOutlook(cv.ID, "facture"); !r.OK || r.Trouves != 0 || r.Dossiers != 0 {
		t.Fatalf("recherche dans le texte d'un compte Gmail vide : %+v", r)
	}
	if tot, err := a.TotauxRecherche(cv.ID, "", "", "facture", ""); err != nil || tot.Nombre != 0 || !tot.Texte {
		t.Fatalf("totaux d'un compte Gmail vide : %+v %v", tot, err)
	}
	if _, err := a.Carte(cv.ID, cache.RequeteCarte{Axes: []string{"domaine"}, Metrique: "taille", Mots: cache.Mots{Recherche: "facture", Texte: true}}); err != nil {
		t.Fatalf("carte Gmail sous recherche : %v", err)
	}
}
