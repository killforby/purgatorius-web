package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/microsoft"
	"github.com/louis49/purgatorius/internal/secrets"
	"github.com/louis49/purgatorius/internal/synchro"
)

// La synchro d'un compte Microsoft : lecture dossier par dossier avec un
// jeton renouvele, carte par dossier, Purgatoire utilisable, corbeille
// refusee (rien n'est modifie dans la boite), puis les erreurs propres a
// Microsoft (boite refusee en IMAP, connexion a refaire).
func TestSynchroMicrosoft(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons,
		`{"access_token":"ACCES-2","refresh_token":"RAFRAICHIR-2","expires_in":3600}`,
		`{"access_token":"ACCES-3","refresh_token":"RAFRAICHIR-3","expires_in":3600}`,
		`{"error":"invalid_grant","error_description":"AADSTS70000"}`}}
	j := func(jour int) time.Time { return time.Date(2024, 5, jour, 8, 0, 0, 0, time.UTC) }
	o := &imaptest.Outlook{
		Adresse: "synchro@hotmail.example", Jeton: "ACCES-2",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 21, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: j(1), De: "a@x.example", Objet: "un"},
				{UID: 2, Taille: 2000, Date: j(2), Lu: true, De: "b@y.example", Objet: "deux"},
			}},
			{Nom: "Sent", Attributs: `\HasNoChildren \Sent`, UIDValidity: 22, Contenu: []imaptest.Message{
				{UID: 1, Taille: 300, Date: j(3), Lu: true, De: "synchro@hotmail.example", A: "a@x.example", Objet: "trois"},
			}},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, UIDValidity: 23, Contenu: []imaptest.Message{
				{UID: 5, Taille: 400, Date: j(4), De: "pub@z.example", Objet: "quatre"},
			}},
		},
	}
	a := appMicrosoft(t, f, o)
	fin := make(chan FinSynchro, 4)
	etapes := make(chan string, 64)
	a.emettre = func(nom string, d any) {
		switch x := d.(type) {
		case Progression:
			select {
			case etapes <- x.Etape:
			default:
			}
		case FinSynchro:
			if nom == EvTerminee || nom == EvErreur {
				fin <- x
			}
		}
	}
	a.DemarrerConnexionMicrosoft("synchro@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Synchro", Adresse: "synchro@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.fermerLecteur(cv.ID) })
	// attendre : fin de la synchro en cours. L'evenement part avant que la
	// synchro soit retiree des synchros en cours : on attend aussi ce retrait,
	// sans quoi le lancement suivant serait sans effet.
	attendre := func() FinSynchro {
		t.Helper()
		select {
		case x := <-fin:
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

	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" || x.Lus != 4 || x.Total != 4 {
		t.Fatalf("synchro : %+v", x)
	}
	close(etapes)
	vues := map[string]bool{}
	for e := range etapes {
		vues[e] = true
	}
	if !vues[synchro.EtapeEntetes] || !vues[synchro.EtapeTerminee] || vues[synchro.EtapeCategories] {
		t.Errorf("etapes : %v", vues)
	}
	etapes = make(chan string, 64)
	reg, _ := comptes.Lire()
	if c, ok := reg.Compte(cv.ID); !ok || !c.SynchroComplete || c.DerniereSynchro == nil {
		t.Fatalf("compte apres synchro : %+v", c)
	}
	// Le jeton de rafraichissement renouvele pendant la synchro est au coffre.
	if s, _ := secrets.Lire(secrets.Cle{ID: cv.ID, Adresse: cv.Adresse}); s != "RAFRAICHIR-2" {
		t.Errorf("jeton de rafraichissement : %q", s)
	}
	// Un cache synchronise n'est pas pris pour un cache absent au demarrage.
	a.verifierCaches()
	reg, _ = comptes.Lire()
	if c, _ := reg.Compte(cv.ID); !c.SynchroComplete {
		t.Error("compte Microsoft repasse en premiere synchro par verifierCaches")
	}

	n, err := a.Carte(cv.ID, cache.RequeteCarte{Axes: []string{"dossier", "expediteur"}, Metrique: "nombre"})
	if err != nil {
		t.Fatal(err)
	}
	par := map[string]int{}
	for _, x := range n.Noeuds {
		par[x.Cle] = x.Nombre
	}
	if n.Nombre != 4 || par["Inbox"] != 2 || par["Sent"] != 1 || par["Deleted"] != 1 {
		t.Errorf("carte par dossier : %+v", n)
	}

	// Purgatoire : utilisable ; la mise a la corbeille est refusee et rien
	// n'est demande au serveur.
	idx, err := a.IndexListe(cv.ID, cache.RequeteListe{Chemin: []cache.Filtre{{Axe: "dossier", Valeur: "Inbox"}}, Tri: "taille"})
	if err != nil || len(idx.UIDs) != 2 {
		t.Fatalf("liste : %+v %v", idx, err)
	}
	if lot, err := a.EnvoyerPurgatoire(cv.ID, idx.UIDs[:1]); err != nil || lot.Nombre != 1 {
		t.Fatalf("envoi au Purgatoire : %+v %v", lot, err)
	}
	if e, err := a.EtatPurgatoire(cv.ID); err != nil || e.Nombre != 1 || e.TotalNombre != 4 {
		t.Fatalf("purgatoire : %+v %v", e, err)
	}
	avant := len(o.Commandes())
	if r := a.MettreALaCorbeille(cv.ID, 1); r.Code == "" {
		t.Fatalf("mise a la corbeille acceptee pour une boite Outlook : %+v", r)
	}
	if len(o.Commandes()) != avant {
		t.Error("la corbeille refusee a quand meme parle au serveur")
	}
	o.VerifierLectureSeule(t)

	// Jeton accepte par Microsoft mais refuse par la boite (IMAP coupe).
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != erreurMSIMAP {
		t.Fatalf("boite refusee : %+v", x)
	}
	// Jeton de rafraichissement perime : connexion a refaire.
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != erreurMSReconnexion {
		t.Fatalf("connexion perimee : %+v", x)
	}
	// Les echecs n'ont rien retire : la carte et le Purgatoire sont intacts.
	if e, err := a.EtatPurgatoire(cv.ID); err != nil || e.Nombre != 1 || e.TotalNombre != 4 {
		t.Fatalf("purgatoire apres les echecs : %+v %v", e, err)
	}
	if err := a.SupprimerCompte(cv.ID); err != nil {
		t.Fatal(err)
	}
}

// Classement des erreurs de synchro d'une boite Outlook pour l'IHM.
func TestCodesSynchroMicrosoft(t *testing.T) {
	code := NewApp().lectureMicrosoft(comptes.Compte{}).code
	cas := []struct {
		err  error
		code string
	}{
		{&imap.ErreurServeur{Commande: "UID FETCH", Statut: "NO", Texte: "Request is throttled. Suggested Backoff Time: 25000 milliseconds"}, erreurMSLimite},
		{&imap.ErreurServeur{Commande: "UID FETCH", Statut: "NO", Texte: "Server error"}, synchro.ErreurAutre},
		{fmt.Errorf("AUTHENTICATE : %w", imap.ErrAuthentification), erreurMSIMAP},
		{microsoft.ErrReconnexion, erreurMSReconnexion},
		{secrets.ErrAbsent, erreurMSReconnexion},
		{context.Canceled, synchro.ErreurAnnulee},
		{synchro.ErrAucunDossier, synchro.ErreurAutre},
		{&net.OpError{Op: "dial", Err: errors.New("refuse")}, synchro.ErreurReseau},
	}
	for _, c := range cas {
		if got := code(c.err); got != c.code {
			t.Errorf("%v : code %q, attendu %q", c.err, got, c.code)
		}
	}
}
