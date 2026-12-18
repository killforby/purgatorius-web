package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Le binaire de test sert aussi de moteur : relance avec cette variable, il
// ne joue pas les tests mais fait tourner un faux moteur (voir TestMain).
const (
	envMoteurTest = "PURGATORIUS_TEST_MOTEUR"
	envNomTest    = "PURGATORIUS_TEST_NOM"
	envTemoinTest = "PURGATORIUS_TEST_TEMOIN"
	envSourdTest  = "PURGATORIUS_TEST_SOURD"
)

type moteurEnfant struct {
	nom     string
	emettre func(string, any)
}

func (m *moteurEnfant) Qui() string           { return m.nom }
func (m *moteurEnfant) Pid() int              { return os.Getpid() }
func (m *moteurEnfant) Echo(s string) string  { return s }
func (m *moteurEnfant) Refuser() error        { return errors.New("lecture_seule") }
func (m *moteurEnfant) Env(nom string) string { return os.Getenv(nom) }
func (m *moteurEnfant) Mourir()               { os.Exit(3) }
func (m *moteurEnfant) Dormir(ms int) string {
	time.Sleep(time.Duration(ms) * time.Millisecond)
	return "reveille"
}
func (m *moteurEnfant) Annoncer(n int) {
	for i := range n {
		m.emettre("essai", map[string]any{"n": i, "de": m.nom})
	}
}
func (m *moteurEnfant) Bavarder() {
	fmt.Println("sur la sortie standard")
	fmt.Fprintln(os.Stderr, "sur la sortie d'erreur")
}

var methodesEnfant = []string{"Qui", "Pid", "Echo", "Refuser", "Env", "Mourir", "Dormir", "Annoncer", "Bavarder"}

func moteurDeTest() int {
	nom, temoin := os.Getenv(envNomTest), os.Getenv(envTemoinTest)
	err := ServirMoteur(os.NewFile(3, "appels"), os.NewFile(4, "reponses"), func(emettre func(string, any)) (any, []string, func()) {
		return &moteurEnfant{nom, emettre}, methodesEnfant, func() {
			if os.Getenv(envSourdTest) != "" {
				time.Sleep(30 * time.Second) // un moteur qui ne s'arrete pas
			}
			_ = os.WriteFile(temoin, []byte("arrete "+nom), 0o600)
		}
	})
	if err != nil {
		return 1
	}
	return 0
}

// tamponSur : un journal que plusieurs goroutines ecrivent.
type tamponSur struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (t *tamponSur) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.b.Write(p)
}

func (t *tamponSur) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.b.String()
}

type bancProcessus struct {
	t       *testing.T
	p       *Processus
	dossier string
	journal *tamponSur
	mu      sync.Mutex
	heure   time.Time
	effaces []string
	sourd   bool
}

func nouveauBancProcessus(t *testing.T) *bancProcessus {
	t.Helper()
	binaire, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b := &bancProcessus{t: t, dossier: t.TempDir(), journal: &tamponSur{}, heure: time.Now()}
	b.p, err = NouveauxProcessus(OptionsProcessus{
		Executable: binaire,
		Environnement: func(id string) ([]string, error) {
			if id == "interdit" {
				return nil, errors.New("pas de moteur pour cette personne")
			}
			env := append(os.Environ(), envMoteurTest+"=1", envNomTest+"="+id, envTemoinTest+"="+b.temoin(id))
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.sourd {
				env = append(env, envSourdTest+"=1")
			}
			return env, nil
		},
		Effacer: func(id string) error {
			b.mu.Lock()
			defer b.mu.Unlock()
			// Le moteur doit deja etre arrete quand ses donnees sont effacees.
			if _, err := os.Stat(b.temoin(id)); err != nil {
				return errors.New("moteur encore en marche")
			}
			b.effaces = append(b.effaces, id)
			return nil
		},
		Journal:    b.journal,
		Maintenant: func() time.Time { b.mu.Lock(); defer b.mu.Unlock(); return b.heure },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.p.Fermer)
	return b
}

func (b *bancProcessus) temoin(id string) string { return filepath.Join(b.dossier, id+".temoin") }

func (b *bancProcessus) moteur(id string) Moteur {
	b.t.Helper()
	m, err := b.p.Moteur(id)
	if err != nil {
		b.t.Fatalf("moteur %s : %v", id, err)
	}
	return m
}

// appel : un appel qui doit reussir ; rend le resultat en JSON.
func (b *bancProcessus) appel(m Moteur, methode string, args ...any) string {
	b.t.Helper()
	var bruts []json.RawMessage
	for _, a := range args {
		x, _ := json.Marshal(a)
		bruts = append(bruts, x)
	}
	r, erreurMoteur, err := m.Appeler(methode, bruts)
	if err != nil || erreurMoteur != nil {
		b.t.Fatalf("%s : %v / %v", methode, erreurMoteur, err)
	}
	return string(r)
}

func attendre(t *testing.T, quoi string, condition func() bool) {
	t.Helper()
	for limite := time.Now().Add(10 * time.Second); !condition(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(limite) {
			t.Fatalf("toujours pas : %s", quoi)
		}
	}
}

func TestProcessusAppels(t *testing.T) {
	b := nouveauBancProcessus(t)
	m := b.moteur("alice")
	if r := b.appel(m, "Qui"); r != `"alice"` {
		t.Errorf("Qui : %s", r)
	}
	texte := "accents é à, guillemets \" et \\, saut\nde ligne,  , 日本"
	var relu string
	if json.Unmarshal([]byte(b.appel(m, "Echo", texte)), &relu) != nil || relu != texte {
		t.Errorf("Echo : %q", relu)
	}
	gros := strings.Repeat("0123456789abcdef", 200_000) // 3,2 Mo : bien plus qu'un tube
	if json.Unmarshal([]byte(b.appel(m, "Echo", gros)), &relu) != nil || relu != gros {
		t.Errorf("gros Echo : %d octets relus", len(relu))
	}
	if r := b.appel(m, "Bavarder"); r != "null" {
		t.Errorf("methode sans resultat : %s", r)
	}
	// L'erreur du moteur revient telle quelle ; l'appel mal forme a part.
	if _, erreurMoteur, err := m.Appeler("Refuser", nil); err != nil || erreurMoteur == nil || erreurMoteur.Error() != "lecture_seule" {
		t.Errorf("Refuser : %v / %v", erreurMoteur, err)
	}
	var mal *erreurAppel
	if _, _, err := m.Appeler("Inconnue", nil); !errors.As(err, &mal) || mal.statut != 404 {
		t.Errorf("methode inconnue : %v", err)
	}
	if _, _, err := m.Appeler("Echo", []json.RawMessage{json.RawMessage(`12`)}); !errors.As(err, &mal) || mal.statut != 400 {
		t.Errorf("mauvais argument : %v", err)
	}
	if _, _, err := m.Appeler("Echo", nil); !errors.As(err, &mal) || mal.statut != 400 {
		t.Errorf("argument manquant : %v", err)
	}
	// Ce que le moteur ecrit sur ses sorties va au journal, avec son nom, et
	// ne se mele pas aux reponses.
	attendre(t, "journal du moteur", func() bool {
		j := b.journal.String()
		return strings.Contains(j, "[alice] sur la sortie standard\n") && strings.Contains(j, "[alice] sur la sortie d'erreur\n")
	})
	if r := b.appel(m, "Qui"); r != `"alice"` {
		t.Errorf("apres le bavardage : %s", r)
	}
}

func TestProcessusSepares(t *testing.T) {
	b := nouveauBancProcessus(t)
	alice, bruno := b.moteur("alice"), b.moteur("bruno")
	if a, c := b.appel(alice, "Pid"), b.appel(bruno, "Pid"); a == c || a == fmt.Sprint(os.Getpid()) {
		t.Errorf("un seul processus : %s %s", a, c)
	}
	if b.appel(alice, "Qui") != `"alice"` || b.appel(bruno, "Qui") != `"bruno"` {
		t.Error("appels croises")
	}
	// Chaque moteur a son environnement (son dossier de donnees y figure).
	if b.appel(alice, "Env", envNomTest) != `"alice"` || b.appel(bruno, "Env", envNomTest) != `"bruno"` {
		t.Error("environnements croises")
	}
	// Les evenements de l'un ne vont pas au flux de l'autre.
	da, db := alice.Evenements(), bruno.Evenements()
	b.appel(alice, "Annoncer", 3)
	attendre(t, "evenements d'alice", func() bool { return da.suivant() == 4 })
	b.appel(bruno, "Annoncer", 1)
	attendre(t, "evenement de bruno", func() bool { return db.suivant() == 2 })
	evA, _, _ := da.depuis(1)
	evB, _, _ := db.depuis(1)
	if len(evA) != 3 || string(evA[2]) != `{"nom":"essai","donnees":{"de":"alice","n":2}}` {
		t.Errorf("evenements d'alice : %s", evA)
	}
	if len(evB) != 1 || string(evB[0]) != `{"nom":"essai","donnees":{"de":"bruno","n":0}}` {
		t.Errorf("evenements de bruno : %s", evB)
	}
	// Le meme moteur est rendu tant qu'il tourne.
	if again := b.moteur("alice"); again != alice || again.Evenements() != da {
		t.Error("moteur relance sans raison")
	}
	if _, err := b.p.Moteur("interdit"); !errors.Is(err, ErrMoteurIndisponible) {
		t.Errorf("personne sans environnement : %v", err)
	}
}

func TestProcessusConcurrence(t *testing.T) {
	b := nouveauBancProcessus(t)
	m := b.moteur("alice")
	debut := time.Now()
	var attente sync.WaitGroup
	for i := range 24 {
		attente.Add(1)
		go func() {
			defer attente.Done()
			if i%2 == 0 {
				if r := b.appel(m, "Dormir", 200); r != `"reveille"` {
					t.Errorf("Dormir : %s", r)
				}
				return
			}
			moi := fmt.Sprintf("appel-%d", i)
			if r := b.appel(m, "Echo", moi); r != `"`+moi+`"` {
				t.Errorf("reponse d'un autre appel : %s pour %s", r, moi)
			}
		}()
	}
	attente.Wait()
	// Douze attentes de 200 ms menees de front, pas l'une apres l'autre.
	if d := time.Since(debut); d > 1500*time.Millisecond {
		t.Errorf("appels traites a la file : %v", d)
	}
}

func TestProcessusPanne(t *testing.T) {
	b := nouveauBancProcessus(t)
	m := b.moteur("alice")
	pid, d := b.appel(m, "Pid"), m.Evenements()
	enCours := make(chan error, 1)
	go func() { _, _, err := m.Appeler("Dormir", []json.RawMessage{json.RawMessage(`5000`)}); enCours <- err }()
	time.Sleep(100 * time.Millisecond)
	if _, _, err := m.Appeler("Mourir", nil); !errors.Is(err, ErrMoteurIndisponible) {
		t.Fatalf("appel a un moteur qui meurt : %v", err)
	}
	// L'appel en cours echoue lui aussi, au lieu d'attendre pour toujours.
	select {
	case err := <-enCours:
		if !errors.Is(err, ErrMoteurIndisponible) {
			t.Errorf("appel en cours : %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("l'appel en cours attend encore un moteur mort")
	}
	// Les pages ouvertes sont prevenues.
	select {
	case <-d.fin:
	case <-time.After(5 * time.Second):
		t.Fatal("flux d'evenements laisse ouvert sur un moteur mort")
	}
	attendre(t, "moteur note comme arrete", func() bool {
		_, _, err := m.Appeler("Qui", nil)
		return errors.Is(err, ErrMoteurIndisponible)
	})
	if dd := m.Evenements(); dd == d {
		t.Error("le diffuseur du moteur mort est encore servi")
	} else {
		select {
		case <-dd.fin:
		default:
			t.Error("diffuseur ouvert pour un moteur arrete")
		}
	}
	// La demande suivante le relance : nouveau processus, nouveau flux.
	m2 := b.moteur("alice")
	if p2 := b.appel(m2, "Pid"); p2 == pid {
		t.Error("meme processus apres la panne")
	}
	if m2.Evenements() == d || m2.Evenements().epoque == d.epoque {
		t.Error("meme flux apres la panne")
	}
	// Un moteur qui meurt sans cesse n'est pas relance sans fin.
	for i := 2; i <= relancesMax; i++ {
		_, _, _ = b.moteur("alice").Appeler("Mourir", nil)
		attendre(t, "moteur arrete", func() bool { _, _, err := m.Appeler("Qui", nil); return err != nil })
	}
	if _, err := b.p.Moteur("alice"); !errors.Is(err, ErrMoteurIndisponible) {
		t.Fatalf("relance de trop : %v", err)
	}
	// Les autres personnes ne sont pas touchees.
	if r := b.appel(b.moteur("bruno"), "Qui"); r != `"bruno"` {
		t.Errorf("bruno : %s", r)
	}
	b.mu.Lock()
	b.heure = b.heure.Add(fenetreRelances + time.Second)
	b.mu.Unlock()
	if r := b.appel(b.moteur("alice"), "Qui"); r != `"alice"` {
		t.Errorf("apres le delai : %s", r)
	}
}

func TestProcessusArret(t *testing.T) {
	b := nouveauBancProcessus(t)
	alice, bruno := b.moteur("alice"), b.moteur("bruno")
	pid, d := b.appel(alice, "Pid"), alice.Evenements()
	b.p.Arreter("alice")
	// Arret propre : le moteur a eu le temps de fermer ce qu'il avait ouvert.
	if brut, err := os.ReadFile(b.temoin("alice")); err != nil || string(brut) != "arrete alice" {
		t.Fatalf("moteur tue au lieu d'etre arrete : %q %v", brut, err)
	}
	select {
	case <-d.fin:
	default:
		t.Error("flux laisse ouvert apres l'arret")
	}
	if _, _, err := alice.Appeler("Qui", nil); !errors.Is(err, ErrMoteurIndisponible) {
		t.Errorf("appel apres l'arret : %v", err)
	}
	if _, err := os.Stat(b.temoin("bruno")); err == nil || b.appel(bruno, "Qui") != `"bruno"` {
		t.Error("l'arret d'alice a touche bruno")
	}
	b.p.Arreter("alice")    // deja arrete : sans effet
	b.p.Arreter("personne") // jamais lance : sans effet
	// Une nouvelle demande le relance.
	if p2 := b.appel(b.moteur("alice"), "Pid"); p2 == pid {
		t.Error("meme processus apres l'arret")
	}

	// Supprimer : arret, puis effacement des donnees (jamais l'inverse).
	_ = os.Remove(b.temoin("alice"))
	if err := b.p.Supprimer("alice"); err != nil {
		t.Fatalf("Supprimer : %v", err)
	}
	if len(b.effaces) != 1 || b.effaces[0] != "alice" {
		t.Errorf("effaces : %v", b.effaces)
	}
	// Une personne dont le moteur ne tournait pas : ses donnees s'effacent
	// quand meme (ici refuse par le banc, faute de temoin d'arret).
	if err := b.p.Supprimer("jamais-lance"); err == nil {
		t.Error("Supprimer n'a pas rendu l'erreur de l'effacement")
	}

	// Fermer : tous les moteurs s'arretent, plus aucun n'est lance.
	b.moteur("chloe")
	b.p.Fermer()
	for _, id := range []string{"bruno", "chloe"} {
		if _, err := os.Stat(b.temoin(id)); err != nil {
			t.Errorf("%s pas arrete a la fermeture", id)
		}
	}
	if _, err := b.p.Moteur("bruno"); !errors.Is(err, ErrMoteurIndisponible) {
		t.Errorf("moteur lance apres la fermeture : %v", err)
	}
}

// Un moteur qui ne s'arrete pas est tue, passe son delai.
func TestProcessusSourd(t *testing.T) {
	sauve := delaiArretMoteur
	delaiArretMoteur = 400 * time.Millisecond
	defer func() { delaiArretMoteur = sauve }()
	b := nouveauBancProcessus(t)
	b.sourd = true
	m := b.moteur("alice")
	b.appel(m, "Qui")
	debut := time.Now()
	b.p.Arreter("alice")
	if d := time.Since(debut); d < 400*time.Millisecond || d > 5*time.Second {
		t.Errorf("arret en %v", d)
	}
	if _, err := os.Stat(b.temoin("alice")); err == nil {
		t.Error("le moteur sourd s'est arrete de lui-meme : le test ne prouve rien")
	}
	if _, _, err := m.Appeler("Qui", nil); !errors.Is(err, ErrMoteurIndisponible) {
		t.Errorf("moteur encore joignable : %v", err)
	}
	if !strings.Contains(b.journal.String(), "") { // le journal reste lisible
		t.Error("journal")
	}
}

func TestNouveauxProcessusRefus(t *testing.T) {
	bon := OptionsProcessus{Executable: "x", Environnement: func(string) ([]string, error) { return nil, nil }, Effacer: func(string) error { return nil }}
	for nom, change := range map[string]func(*OptionsProcessus){
		"sans executable":    func(o *OptionsProcessus) { o.Executable = "" },
		"sans environnement": func(o *OptionsProcessus) { o.Environnement = nil },
		"sans effacement":    func(o *OptionsProcessus) { o.Effacer = nil },
	} {
		o := bon
		change(&o)
		if _, err := NouveauxProcessus(o); err == nil {
			t.Errorf("%s : accepte", nom)
		}
	}
	// Binaire introuvable : pas de moteur, et pas de relance sans fin.
	p, err := NouveauxProcessus(OptionsProcessus{Executable: filepath.Join(t.TempDir(), "absent"), Environnement: bon.Environnement, Effacer: bon.Effacer})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= relancesMax; i++ {
		if _, err := p.Moteur("alice"); !errors.Is(err, ErrMoteurIndisponible) {
			t.Fatalf("essai %d : %v", i, err)
		}
	}
}

// ServirMoteur, sans processus : ce que le moteur fait d'une ligne illisible,
// d'une liste de methodes fausse, et de la fin de ses appels.
func TestServirMoteur(t *testing.T) {
	lectureAppels, ecritureAppels := io.Pipe()
	lectureReponses, ecritureReponses := io.Pipe()
	arrete := make(chan struct{})
	fini := make(chan error, 1)
	go func() {
		fini <- ServirMoteur(lectureAppels, ecritureReponses, func(emettre func(string, any)) (any, []string, func()) {
			emettre("avant", 1)
			emettre("illisible", make(chan int)) // ignore, sans rien casser
			return &moteurEnfant{"local", emettre}, []string{"Qui", "Echo"}, func() { close(arrete) }
		})
	}()
	lignes := json.NewDecoder(lectureReponses)
	lire := func() ligneMoteur {
		var l ligneMoteur
		if err := lignes.Decode(&l); err != nil {
			t.Fatalf("lecture : %v", err)
		}
		return l
	}
	if l := lire(); l.N != "avant" || string(l.D) != "1" {
		t.Fatalf("evenement : %+v", l)
	}
	if l := lire(); !l.Pret {
		t.Fatalf("annonce : %+v", l)
	}
	_, _ = io.WriteString(ecritureAppels, "ceci n'est pas du JSON\n\n{\"i\":0,\"m\":\"Qui\"}\n{\"i\":7,\"m\":\"Qui\",\"a\":[]}\n")
	if l := lire(); l.I != 7 || string(l.R) != `"local"` {
		t.Fatalf("reponse : %+v", l)
	}
	// Une methode hors de la liste n'est pas joignable, meme si elle existe.
	_, _ = io.WriteString(ecritureAppels, "{\"i\":8,\"m\":\"Mourir\",\"a\":[]}\n")
	if l := lire(); l.I != 8 || l.X == nil || l.X.S != 404 {
		t.Fatalf("methode hors liste : %+v", l)
	}
	ecritureAppels.Close()
	select {
	case err := <-fini:
		if err != nil {
			t.Errorf("fin : %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("le moteur ne s'arrete pas a la fin de ses appels")
	}
	select {
	case <-arrete:
	default:
		t.Error("moteur pas arrete proprement")
	}
	// Liste de methodes fausse : le moteur refuse de servir, et s'arrete.
	arrete2 := false
	err := ServirMoteur(strings.NewReader(""), io.Discard, func(func(string, any)) (any, []string, func()) {
		return &moteurEnfant{}, []string{"Disparue"}, func() { arrete2 = true }
	})
	if err == nil || !arrete2 {
		t.Errorf("liste fausse : %v, arrete=%v", err, arrete2)
	}
}
