package historique

import (
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/louis49/purgatorius/internal/store"
)

func racine(t *testing.T) {
	t.Helper()
	ancien, err := store.Dir()
	if err != nil {
		t.Fatal(err)
	}
	store.DefinirRacinePourTests(t.TempDir())
	t.Cleanup(func() { store.DefinirRacinePourTests(ancien) })
}

func dates(l []Entree) []int64 {
	out := make([]int64, len(l))
	for i, e := range l {
		out[i] = e.Date
	}
	return out
}

// Le journal : ecrit a la suite, relu du plus recent au plus ancien, en
// fichier lisible par son seul proprietaire.
func TestAjouterEtLire(t *testing.T) {
	racine(t)
	if l, err := Lire(); err != nil || len(l) != 0 {
		t.Fatalf("journal absent : %+v %v", l, err)
	}
	a := Entree{Date: 100, Compte: "c1", Nom: "Perso", Action: VidageCorbeille, Mode: Manuel, Nombre: 12, Taille: 3400, Issue: Fait}
	b := Entree{Date: 300, Compte: "c1", Nom: "Perso", Action: Desinscription, Mode: Manuel, Issue: Echec, Code: "refus", Qui: "lettre@veepee.example"}
	c := Entree{Date: 200, Compte: "c2", Nom: "Pro", Action: BlocageDeplace, Mode: Auto, Nombre: 3, Taille: 90, Laisses: 1, Issue: Partiel}
	// Meme date que b, ecrite apres : elle passe devant.
	d := Entree{Date: 300, Compte: "c2", Action: Bloque, Mode: Manuel, Issue: Fait, Qui: "info@shein.example"}
	for _, e := range []Entree{a, b, c, d} {
		if err := Ajouter(e); err != nil {
			t.Fatal(err)
		}
	}
	l, err := Lire()
	if err != nil || !reflect.DeepEqual(l, []Entree{d, b, c, a}) {
		t.Fatalf("lecture : %+v %v", l, err)
	}
	p, _ := store.CheminAbsolu(Fichier)
	info, err := os.Stat(p)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Fatalf("droits du journal : %v %v", info.Mode().Perm(), err)
	}
	// Une ligne par action, sans champ vide.
	data, _ := os.ReadFile(p)
	lignes := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lignes) != 4 || lignes[0] != `{"date":100,"compte":"c1","nom":"Perso","action":"vidage_corbeille","mode":"manuel","nombre":12,"taille":3400,"issue":"fait"}` {
		t.Fatalf("fichier : %q", lignes)
	}
	if !a.Definitive() || b.Definitive() || c.Definitive() || !(Entree{Action: VidageIndesirables}).Definitive() || (Entree{Action: Corbeille}).Definitive() {
		t.Fatal("suppressions definitives mal reconnues")
	}
}

// Une ligne abimee ou incomplete (ecriture interrompue) ne fait pas perdre
// les autres, et la suivante s'ecrit normalement.
func TestLignesAbimees(t *testing.T) {
	racine(t)
	if err := Ajouter(Entree{Date: 1, Compte: "c", Action: Corbeille, Issue: Fait, Nombre: 2}); err != nil {
		t.Fatal(err)
	}
	p, _ := store.CheminAbsolu(Fichier)
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	// Du bruit, une ligne sans action, une sans date, une ligne vide, puis
	// une ligne coupee en plein milieu (pas de saut de ligne final).
	if _, err := f.WriteString("pas du json\n{\"date\":5,\"compte\":\"c\"}\n{\"compte\":\"c\",\"action\":\"lien\"}\n\n{\"date\":9,\"compte\":\"c\",\"act"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	l, err := Lire()
	if err != nil || len(l) != 1 || l[0].Date != 1 {
		t.Fatalf("lecture avec lignes abimees : %+v %v", l, err)
	}
	// La ligne coupee n'a pas de fin : la suivante part a la ligne, elle ne
	// s'y colle pas.
	if err := Ajouter(Entree{Date: 10, Compte: "c", Action: Lien, Issue: Fait}); err != nil {
		t.Fatal(err)
	}
	if err := Ajouter(Entree{Date: 11, Compte: "c", Action: Lien, Issue: Fait}); err != nil {
		t.Fatal(err)
	}
	if l, err = Lire(); err != nil || !reflect.DeepEqual(dates(l), []int64{11, 10, 1}) {
		t.Fatalf("apres une ligne coupee : %v %v", dates(l), err)
	}
	// L'elagage remet le fichier au propre.
	if n, err := Elaguer(11, 0); err != nil || n != 2 {
		t.Fatalf("elagage : %d %v", n, err)
	}
	data, _ := os.ReadFile(p)
	if string(data) != "{\"date\":11,\"compte\":\"c\",\"action\":\"lien\",\"issue\":\"fait\"}\n" {
		t.Fatalf("fichier apres elagage : %q", data)
	}
}

// L'elagage : par l'age, puis par le nombre (les plus anciennes partent, a
// date egale les premieres ecrites). L'ordre d'ecriture des lignes gardees
// ne change pas.
func TestElaguer(t *testing.T) {
	racine(t)
	if n, err := Elaguer(50, 10); err != nil || n != 0 {
		t.Fatalf("journal absent : %d %v", n, err)
	}
	// Ordre d'ecriture volontairement melange (lignes reprises apres coup).
	for i, d := range []int64{50, 10, 40, 40, 30, 60, 40, 20} {
		if err := Ajouter(Entree{Date: d, Compte: "c", Action: Corbeille, Issue: Fait, Nombre: i + 1}); err != nil {
			t.Fatal(err)
		}
	}
	nombres := func() []int {
		t.Helper()
		p, _ := store.CheminAbsolu(Fichier)
		data, _ := os.ReadFile(p)
		var out []int
		for _, ligne := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			i := strings.Index(ligne, `"nombre":`)
			n := 0
			for _, c := range ligne[i+9:] {
				if c < '0' || c > '9' {
					break
				}
				n = n*10 + int(c-'0')
			}
			out = append(out, n)
		}
		return out
	}
	// Rien a retirer : le fichier n'est pas touche.
	p, _ := store.CheminAbsolu(Fichier)
	avant, _ := os.Stat(p)
	if n, err := Elaguer(10, 8); err != nil || n != 0 {
		t.Fatalf("rien a elaguer : %d %v", n, err)
	}
	// (Une reecriture remplace le fichier : ce ne serait plus le meme.)
	if apres, _ := os.Stat(p); !os.SameFile(avant, apres) {
		t.Fatal("fichier reecrit alors que rien ne partait")
	}
	if n, err := Elaguer(0, 0); err != nil || n != 0 {
		t.Fatalf("sans limite : %d %v", n, err)
	}
	// Par l'age : ce qui date d'avant 20 part, la limite reste.
	if n, err := Elaguer(20, 0); err != nil || n != 1 || !reflect.DeepEqual(nombres(), []int{1, 3, 4, 5, 6, 7, 8}) {
		t.Fatalf("par l'age : %d %v, reste %v", n, err, nombres())
	}
	// Par le nombre : cinq lignes au plus. Partent les deux plus anciennes
	// (dates 20 et 30). Les trois lignes de date 40 restent.
	if n, err := Elaguer(0, 5); err != nil || n != 2 || !reflect.DeepEqual(nombres(), []int{1, 3, 4, 6, 7}) {
		t.Fatalf("par le nombre : %d %v, reste %v", n, err, nombres())
	}
	// La borne tombe au milieu des lignes de meme date : les premieres
	// ecrites partent.
	if n, err := Elaguer(0, 3); err != nil || n != 2 || !reflect.DeepEqual(nombres(), []int{1, 6, 7}) {
		t.Fatalf("borne au milieu d'une date : %d %v, reste %v", n, err, nombres())
	}
	// Les deux a la fois.
	if n, err := Elaguer(55, 1); err != nil || n != 2 || !reflect.DeepEqual(nombres(), []int{6}) {
		t.Fatalf("age et nombre : %d %v, reste %v", n, err, nombres())
	}
	if l, err := Lire(); err != nil || len(l) != 1 || l[0].Date != 60 {
		t.Fatalf("lecture apres elagages : %+v %v", l, err)
	}
}

// Un compte supprime n'a plus d'historique ; celui des autres reste.
func TestOublierCompte(t *testing.T) {
	racine(t)
	if n, err := OublierCompte("c1"); err != nil || n != 0 {
		t.Fatalf("journal absent : %d %v", n, err)
	}
	for i, c := range []string{"c1", "c2", "c1", "c10"} {
		if err := Ajouter(Entree{Date: int64(i + 1), Compte: c, Action: Corbeille, Issue: Fait}); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := OublierCompte("c1"); err != nil || n != 2 {
		t.Fatalf("oubli : %d %v", n, err)
	}
	l, err := Lire()
	if err != nil || len(l) != 2 || l[0].Compte != "c10" || l[1].Compte != "c2" {
		t.Fatalf("reste : %+v %v", l, err)
	}
	if n, err := OublierCompte("inconnu"); err != nil || n != 0 {
		t.Fatalf("compte inconnu : %d %v", n, err)
	}
}

// La borne du journal reste celle que l'ecran annonce.
func TestBorne(t *testing.T) {
	if LignesMax != 5000 {
		t.Fatalf("borne du journal : %d", LignesMax)
	}
}
