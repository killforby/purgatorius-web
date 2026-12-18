package app

import (
	"context"
	"log"
	"os"
	"reflect"
	"regexp"
	"slices"
	"sync"
	"testing"
	"time"
)

// La liste des methodes ouvertes a la version web suit exactement les
// methodes exportees de l'App (celles que Wails lie) et les liaisons generees
// pour l'interface : en ajouter une a l'App sans l'inscrire fait echouer ce
// test, et c'est voulu.
func TestMethodesInterface(t *testing.T) {
	liste := slices.Clone(MethodesInterface)
	slices.Sort(liste)
	if !slices.Equal(liste, MethodesInterface) || len(slices.Compact(slices.Clone(liste))) != len(liste) {
		t.Fatal("MethodesInterface doit etre triee et sans doublon")
	}
	var exportees []string
	typ := reflect.TypeOf(NewApp())
	for i := range typ.NumMethod() {
		exportees = append(exportees, typ.Method(i).Name)
	}
	// Le serveur web rend a l'interface le resultat d'une methode, ou son
	// erreur : chaque methode a au plus un resultat, l'erreur en dernier.
	typeErreur := reflect.TypeOf((*error)(nil)).Elem()
	for i := range typ.NumMethod() {
		m := typ.Method(i)
		resultats := 0
		for j := range m.Type.NumOut() {
			if !m.Type.Out(j).Implements(typeErreur) {
				resultats++
			} else if j != m.Type.NumOut()-1 {
				t.Errorf("%s : l'erreur n'est pas le dernier resultat", m.Name)
			}
		}
		if resultats > 1 || m.Type.IsVariadic() {
			t.Errorf("%s : forme que le serveur web ne sait pas relayer (%v)", m.Name, m.Type)
		}
	}
	slices.Sort(exportees)
	if !slices.Equal(exportees, liste) {
		t.Errorf("methodes exportees de l'App et MethodesInterface different :\n%v\n%v", exportees, liste)
	}
	brut, err := os.ReadFile("../../frontend/wailsjs/go/app/App.d.ts")
	if err != nil {
		t.Fatal(err)
	}
	var liees []string
	for _, g := range regexp.MustCompile(`(?m)^export function (\w+)\(`).FindAllSubmatch(brut, -1) {
		liees = append(liees, string(g[1]))
	}
	slices.Sort(liees)
	if !slices.Equal(liees, liste) {
		t.Errorf("liaisons de l'interface et MethodesInterface different :\n%v\n%v", liees, liste)
	}
}

// Le moteur sans fenetre : memes methodes, evenements remis a qui l'a
// demarre, arret propre.
func TestDemarrerSansFenetre(t *testing.T) {
	registreAPart(t)
	t.Cleanup(func() { log.SetOutput(os.Stderr) }) // le journal ouvert par le demarrage
	var mu sync.Mutex
	var recus []string
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	a, arreter := DemarrerSansFenetre(ctx, "9.8.7", func(nom string, _ any) {
		mu.Lock()
		recus = append(recus, nom)
		mu.Unlock()
	})
	if a.Version() != "9.8.7" {
		t.Fatalf("version %q", a.Version())
	}
	if e := a.Etat(); e.Version != "9.8.7" || len(e.Comptes) != 0 {
		t.Fatalf("etat : %+v", e)
	}
	a.emettre("essai", 1)
	mu.Lock()
	if !slices.Contains(recus, "essai") {
		t.Errorf("evenements recus : %v", recus)
	}
	mu.Unlock()
	fini := make(chan struct{})
	go func() { arreter(); close(fini) }()
	select {
	case <-fini:
	case <-time.After(5 * time.Second):
		t.Fatal("l'arret ne se termine pas")
	}
	// Apres l'arret, plus rien ne tourne pour le moteur : son contexte est
	// clos (la veille de la synchro automatique est finie), sans que celui de
	// l'appelant le soit.
	if a.contexte().Err() == nil || ctx.Err() != nil {
		t.Errorf("contextes apres l'arret : moteur %v, appelant %v", a.contexte().Err(), ctx.Err())
	}
	// Sans version : celle de developpement.
	b, arreterB := DemarrerSansFenetre(ctx, "", func(string, any) {})
	if b.Version() != versionDev {
		t.Errorf("version par defaut : %q", b.Version())
	}
	arreterB()
}

// L'arret attend la fin d'une synchro en cours (interrompue), sans depasser
// son delai.
func TestArretSansFenetreAttendLesSynchros(t *testing.T) {
	registreAPart(t)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	a, arreter := DemarrerSansFenetre(context.Background(), "", func(string, any) {})
	ctx, annuler := context.WithCancel(context.Background())
	s := &enCours{annuler: annuler, fini: make(chan struct{})}
	a.mu.Lock()
	a.synchros["essai"] = s
	a.mu.Unlock()
	var fermee time.Time
	go func() {
		<-ctx.Done() // la synchro est interrompue par l'arret...
		time.Sleep(150 * time.Millisecond)
		fermee = time.Now()
		close(s.fini) // ...et rend la main un peu plus tard
	}()
	debut := time.Now()
	arreter()
	if d := time.Since(debut); d < 150*time.Millisecond || d > delaiArret {
		t.Errorf("arret en %v", d)
	}
	select {
	case <-s.fini:
		if time.Now().Before(fermee) {
			t.Error("arret rendu avant la fin de la synchro")
		}
	default:
		t.Error("arret rendu avant la fin de la synchro")
	}
}
