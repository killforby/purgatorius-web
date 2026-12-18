package app

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/comptes"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
	"github.com/louis49/purgatorius/internal/store"
)

// La synchro automatique : toutes les heures, pour chaque compte deja
// synchronise, jamais par-dessus une synchro ou une ecriture, ni pendant que
// la personne se sert de l'ecran ; un compte en echec n'est retente qu'une
// fois par heure.
func TestSynchroAuto(t *testing.T) {
	// La synchro automatique concerne tous les comptes du registre : ce
	// test a le sien, pour ne lancer celle d'aucun compte laisse par un
	// autre test.
	ancien, err := store.Dir()
	if err != nil {
		t.Fatal(err)
	}
	store.DefinirRacinePourTests(t.TempDir())
	t.Cleanup(func() { store.DefinirRacinePourTests(ancien) })
	a := NewApp()
	b := &imaptest.Boite{UIDValidity: 1, Messages: []imaptest.Message{{UID: 1, Taille: 10, Date: time.Date(2024, 5, 1, 8, 0, 0, 0, time.UTC), De: "a@b.example", Objet: "un"}}}
	var panne atomic.Bool
	var connexions atomic.Int32
	a.connecterIMAP = func(ctx context.Context) (*imap.Client, error) {
		connexions.Add(1)
		if panne.Load() {
			return nil, errors.New("dial tcp: reseau coupe")
		}
		return b.Connecter(t), nil
	}
	fins := make(chan FinSynchro, 16)
	a.emettre = func(nom string, d any) {
		if x, ok := d.(FinSynchro); ok && (nom == EvTerminee || nom == EvErreur) {
			fins <- x
		}
	}
	attendre := func() FinSynchro {
		t.Helper()
		select {
		case x := <-fins:
			for limite := time.Now().Add(5 * time.Second); a.SynchroEnCours(x.Compte); time.Sleep(time.Millisecond) {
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
	rien := func(quand time.Time, pourquoi string) {
		t.Helper()
		avant := connexions.Load()
		if l := a.passeSynchroAuto(quand); len(l) != 0 || connexions.Load() != avant {
			t.Fatalf("%s : synchro lancee (%v)", pourquoi, l)
		}
	}
	cv, err := a.AjouterCompte(NouveauCompte{Nom: "Auto", Adresse: "synchro-auto@example.invalid", MotDePasse: "x"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.SupprimerCompte(cv.ID) })
	if e := a.Etat(); !e.SynchroAuto {
		t.Fatalf("la synchro automatique doit etre active par defaut : %+v", e)
	}

	// Un compte jamais synchronise n'est pas lance : sa premiere synchro se
	// fait a l'ecran.
	rien(time.Now().Add(48*time.Hour), "compte jamais synchronise")
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("premiere synchro : %+v", x)
	}
	base := time.Now()

	// Avant l'heure : rien. A l'heure : la synchro part.
	rien(base.Add(periodeSynchroAuto-time.Minute), "avant l'heure")
	if l := a.passeSynchroAuto(base.Add(periodeSynchroAuto + time.Minute)); !slices.Equal(l, []string{cv.ID}) {
		t.Fatalf("a l'heure : %v", l)
	}
	if x := attendre(); x.Code != "" || x.Compte != cv.ID {
		t.Fatalf("synchro automatique : %+v", x)
	}
	// Elle vient de se faire : la suivante attend une heure de plus.
	rien(base.Add(periodeSynchroAuto+2*time.Minute), "juste apres une synchro automatique")
	rien(base.Add(2*periodeSynchroAuto), "moins d'une heure apres le dernier lancement")

	// La personne se sert de l'ecran : la synchro attend qu'elle ait fini.
	quand := base.Add(3 * periodeSynchroAuto)
	a.mu.Lock()
	a.activite = quand.Add(-reposSynchroAuto + time.Second)
	a.mu.Unlock()
	rien(quand, "ecran en cours d'utilisation")
	a.mu.Lock()
	a.activite = quand.Add(-reposSynchroAuto)
	a.mu.Unlock()
	// Une ecriture est en cours dans la boite : pas de synchro, et rien de
	// note, si bien qu'elle part des que l'ecriture est finie.
	a.mu.Lock()
	a.corbeilles[cv.ID] = &ProgressionCorbeille{Compte: cv.ID}
	a.mu.Unlock()
	rien(quand, "ecriture en cours")
	a.mu.Lock()
	delete(a.corbeilles, cv.ID)
	a.mu.Unlock()
	if l := a.passeSynchroAuto(quand); !slices.Equal(l, []string{cv.ID}) {
		t.Fatalf("ecriture finie : %v", l)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("synchro d'apres ecriture : %+v", x)
	}
	// Synchro deja en cours (lancee a la main) : pas de seconde, et rien
	// de note non plus.
	// (Aucune connexion n'est ouverte entre deux synchros : la boite se
	// modifie sans verrou.)
	quand = base.Add(4*periodeSynchroAuto + time.Minute)
	b.Lenteur = 300 * time.Millisecond
	b.Messages = append(b.Messages, imaptest.Message{UID: 2, Taille: 10, Date: time.Date(2024, 5, 2, 8, 0, 0, 0, time.UTC), De: "a@b.example", Objet: "deux"})
	if err := a.LancerSynchro(cv.ID); err != nil {
		t.Fatal(err)
	}
	if !a.SynchroEnCours(cv.ID) {
		t.Fatal("la synchro lente devrait etre en cours")
	}
	avant := connexions.Load()
	if l := a.passeSynchroAuto(quand); len(l) != 0 || connexions.Load() != avant {
		t.Fatalf("synchro deja en cours : seconde synchro lancee (%v)", l)
	}
	a.mu.Lock()
	note := a.essaisAuto[cv.ID]
	a.mu.Unlock()
	if !note.Equal(base.Add(3 * periodeSynchroAuto)) {
		t.Fatalf("lancement note alors que le compte etait pris : %v", note)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("synchro lente : %+v", x)
	}
	b.Lenteur = 0

	// Reglage coupe : plus rien ; remis : la synchro repart. (Les heures du
	// test ne font qu'avancer : le dernier lancement automatique note est
	// celui de base + 3 h.)
	quand = base.Add(6 * periodeSynchroAuto)
	if err := a.DefinirSynchroAuto(false); err != nil {
		t.Fatal(err)
	}
	if e := a.Etat(); e.SynchroAuto {
		t.Fatalf("reglage coupe : %+v", e)
	}
	rien(quand, "synchro automatique coupee")
	if err := a.DefinirSynchroAuto(true); err != nil {
		t.Fatal(err)
	}
	if e := a.Etat(); !e.SynchroAuto {
		t.Fatalf("reglage remis : %+v", e)
	}
	// Compte en echec : retente une fois par heure, pas a chaque battement.
	panne.Store(true)
	if l := a.passeSynchroAuto(quand); !slices.Equal(l, []string{cv.ID}) {
		t.Fatalf("reglage remis : %v", l)
	}
	if x := attendre(); x.Code == "" {
		t.Fatalf("la synchro en panne aurait du echouer : %+v", x)
	}
	rien(quand.Add(battementSynchroAuto), "une minute apres un echec")
	rien(quand.Add(periodeSynchroAuto-time.Second), "moins d'une heure apres un echec")
	if l := a.passeSynchroAuto(quand.Add(periodeSynchroAuto)); !slices.Equal(l, []string{cv.ID}) {
		t.Fatalf("une heure apres un echec : %v", l)
	}
	if x := attendre(); x.Code == "" {
		t.Fatalf("la synchro en panne aurait du echouer : %+v", x)
	}
	panne.Store(false)

	// Deux comptes : chacun a son heure.
	cv2, err := a.AjouterCompte(NouveauCompte{Nom: "Auto 2", Adresse: "synchro-auto-2@example.invalid", MotDePasse: "x"})
	if err != nil {
		t.Fatal(err)
	}
	supprime2 := false
	t.Cleanup(func() {
		if !supprime2 {
			_ = a.SupprimerCompte(cv2.ID)
		}
	})
	if err := a.LancerSynchro(cv2.ID); err != nil {
		t.Fatal(err)
	}
	if x := attendre(); x.Code != "" {
		t.Fatalf("premiere synchro du second compte : %+v", x)
	}
	quand = base.Add(10 * periodeSynchroAuto)
	l := a.passeSynchroAuto(quand)
	slices.Sort(l)
	want := []string{cv.ID, cv2.ID}
	slices.Sort(want)
	if !slices.Equal(l, want) {
		t.Fatalf("deux comptes : %v, attendu %v", l, want)
	}
	attendre()
	attendre()

	// Un compte supprime ne laisse rien derriere lui.
	if err := a.SupprimerCompte(cv2.ID); err != nil {
		t.Fatal(err)
	}
	supprime2 = true
	a.mu.Lock()
	_, reste := a.essaisAuto[cv2.ID]
	a.mu.Unlock()
	if reste {
		t.Fatal("le compte supprime garde un lancement automatique en memoire")
	}
	if l := a.passeSynchroAuto(quand.Add(2 * periodeSynchroAuto)); !slices.Equal(l, []string{cv.ID}) {
		t.Fatalf("apres suppression du second compte : %v", l)
	}
	attendre()

	// Le reglage est garde dans le registre des comptes.
	if err := a.DefinirSynchroAuto(false); err != nil {
		t.Fatal(err)
	}
	if r, err := comptes.Lire(); err != nil || !r.SynchroManuelle {
		t.Fatalf("registre : %+v %v", r, err)
	}
	if err := a.DefinirSynchroAuto(true); err != nil {
		t.Fatal(err)
	}
}

// NoterActivite repousse la synchro automatique.
func TestNoterActivite(t *testing.T) {
	a := NewApp()
	avant := time.Now()
	a.NoterActivite()
	a.mu.Lock()
	vue := a.activite
	a.mu.Unlock()
	if vue.Before(avant) || time.Since(vue) > time.Minute {
		t.Fatalf("activite notee : %v", vue)
	}
}
