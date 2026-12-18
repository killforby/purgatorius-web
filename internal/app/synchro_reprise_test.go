package app

import (
	"sync"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

// Un ecran qui s'ouvre en pleine synchro (page rechargee, second appareil de
// la version web) demande LancerSynchro : la synchro en cours continue, et
// son dernier avancement est redonne aussitot.
func TestLancerSynchroDejaEnCours(t *testing.T) {
	f := &fausseIdentite{code: msCode, jetons: []string{msJetons, `{"access_token":"ACCES-2","refresh_token":"RAFRAICHIR-2","expires_in":3600}`}}
	var contenu []imaptest.Message
	for uid := uint32(1); uid <= 40; uid++ {
		contenu = append(contenu, imaptest.Message{UID: uid, Taille: 1000, Date: time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC), De: "a@x.example", Objet: "un"})
	}
	o := &imaptest.Outlook{
		Adresse: "reprise@hotmail.example", Jeton: "ACCES-2", Lenteur: 1500 * time.Millisecond,
		Dossiers: []imaptest.DossierOutlook{{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 21, Contenu: contenu}},
	}
	a := appMicrosoft(t, f, o)
	var mu sync.Mutex
	var avancements []Progression
	fin := make(chan FinSynchro, 4)
	a.emettre = func(nom string, d any) {
		switch x := d.(type) {
		case Progression:
			mu.Lock()
			avancements = append(avancements, x)
			mu.Unlock()
		case FinSynchro:
			if nom == EvTerminee || nom == EvErreur {
				fin <- x
			}
		}
	}
	nombre := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(avancements)
	}
	a.DemarrerConnexionMicrosoft("reprise@hotmail.example")
	if r := a.AttendreConnexionMicrosoft(); !r.OK {
		t.Fatalf("attente : %+v", r)
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Reprise", Adresse: "reprise@hotmail.example", Fournisseur: comptes.FournisseurMicrosoft})
	if err != nil {
		t.Fatal(err)
	}
	// Le dossier de donnees est commun aux tests du paquet : le compte et son
	// cache s'en vont avec le test (il se rejoue alors a l'identique).
	t.Cleanup(func() {
		if err := a.SupprimerCompte(cv.ID); err != nil {
			t.Errorf("suppression du compte : %v", err)
		}
	})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	// La synchro s'installe dans la lecture lente des messages : des
	// avancements sont partis, puis plus rien ne bouge.
	limite := time.Now().Add(10 * time.Second)
	for vus, calme := -1, 0; calme < 8; {
		if time.Now().After(limite) {
			t.Fatal("la synchro n'avance pas")
		}
		time.Sleep(25 * time.Millisecond)
		if n := nombre(); n == vus && n > 0 {
			calme++
		} else {
			vus, calme = n, 0
		}
	}
	avant := nombre()
	if !a.SynchroEnCours(cv.ID) {
		t.Fatal("la synchro n'est plus en cours")
	}
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	recus := append([]Progression(nil), avancements...)
	mu.Unlock()
	if len(recus) != avant+1 || recus[avant] != recus[avant-1] || recus[avant].Compte != cv.ID {
		t.Fatalf("avancement redonne : %d evenements apres %d, dernier %+v", len(recus), avant, recus[len(recus)-1])
	}
	// Et c'est bien la meme synchro qui continue : une seule fin, sans
	// erreur.
	select {
	case x := <-fin:
		if x.Code != "" || x.Lus != 40 {
			t.Errorf("fin : %+v", x)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("la synchro ne se termine pas")
	}
	select {
	case x := <-fin:
		t.Errorf("seconde synchro lancee : %+v", x)
	case <-time.After(300 * time.Millisecond):
	}
}
