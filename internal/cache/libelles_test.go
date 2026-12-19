package cache

import (
	"reflect"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/imap"
)

// boiteLibelles : une boite Gmail de huit messages.
//
//	uid taille libelles
//	  1    100 \Inbox
//	  2    200 \Inbox, Travail
//	  3    300 Travail, Factures      (archive, deux libelles)
//	  4    400 (aucun)                (archive, sans libelle)
//	  5    500 \Sent
//	  6    600 \Draft
//	  7    700 \Starred, \Important   (archive : marque, mais range nulle part)
//	  8    800 \Inbox, Élan/Été, \Muted
func boiteLibelles(t *testing.T) *Cache {
	t.Helper()
	c := ouvrirTest(t)
	m := func(uid uint32, lu bool, libelles ...string) imap.Message {
		return imap.Message{UID: uid, GmMsgID: uint64(9000 + uid), Taille: int64(uid) * 100, Lu: lu,
			Date: time.Date(2024, 6, int(uid), 9, 0, 0, 0, time.UTC), De: "e@x.example", Objet: "objet " + string(rune('a'+uid)),
			Libelles: libelles, Destinataires: []string{"moi@gmail.example"}}
	}
	msgs := []imap.Message{
		m(1, true, `\Inbox`),
		m(2, false, `\Inbox`, "Travail"),
		m(3, true, "Travail", "Factures"),
		m(4, true),
		m(5, true, `\Sent`),
		m(6, true, `\Draft`),
		m(7, false, `\Starred`, `\Important`),
		m(8, false, `\Inbox`, "Élan/Été", `\Muted`),
	}
	msgs[2].Objet = "facture de juin"
	if err := c.Enregistrer(msgs); err != nil {
		t.Fatal(err)
	}
	return c
}

// uidsSous : les messages que la liste montre sous un filtre.
func uidsSous(t *testing.T, c *Cache, r RequeteListe) []uint32 {
	t.Helper()
	r.Tri = "taille"
	idx, err := c.IndexListe(r)
	if err != nil {
		t.Fatal(err)
	}
	return idx.UIDs
}

func TestFiltreParLibelle(t *testing.T) {
	c := boiteLibelles(t)
	for _, cas := range []struct {
		libelle string
		voulus  []uint32
	}{
		{"", []uint32{1, 2, 3, 4, 5, 6, 7, 8}},
		{`\Inbox`, []uint32{1, 2, 8}},
		{"Travail", []uint32{2, 3}},
		{"Factures", []uint32{3}},
		{"Élan/Été", []uint32{8}},
		{`\Sent`, []uint32{5}},
		{`\Starred`, []uint32{7}},
		// Sans libelle : ni libelle de l'utilisateur, ni reception, envoyes
		// ou brouillons. « Suivi » et « Important » ne rangent pas un message.
		{LibelleSans, []uint32{4, 7}},
		// Libelle inconnu : rien, sans erreur. Pas de correspondance partielle
		// ni de joker.
		{"Trav", nil},
		{"travail", nil},
		{"%", nil},
		{`' OR 1=1 --`, nil},
	} {
		got := uidsSous(t, c, RequeteListe{Mots: Mots{Libelle: cas.libelle}})
		if len(got) != len(cas.voulus) || (len(got) > 0 && !reflect.DeepEqual(got, cas.voulus)) {
			t.Errorf("libelle %q : %v, attendu %v", cas.libelle, got, cas.voulus)
		}
		// Les totaux et la carte comptent les memes messages que la liste.
		n, taille, err := c.Total("", "", Mots{Libelle: cas.libelle})
		var somme int64
		for _, u := range cas.voulus {
			somme += int64(u) * 100
		}
		if err != nil || n != len(cas.voulus) || taille != somme {
			t.Errorf("total sous %q : %d messages, %d octets, %v", cas.libelle, n, taille, err)
		}
		niveau, err := c.Carte(RequeteCarte{Axes: []string{"expediteur"}, Metrique: "taille", Mots: Mots{Libelle: cas.libelle}})
		if err != nil || niveau.Nombre != len(cas.voulus) || niveau.Taille != somme {
			t.Errorf("carte sous %q : %+v %v", cas.libelle, niveau, err)
		}
	}
	// Le libelle s'ajoute aux autres filtres : boite, lecture, recherche, chemin.
	if got := uidsSous(t, c, RequeteListe{Lecture: "nonlu", Mots: Mots{Libelle: `\Inbox`}}); !reflect.DeepEqual(got, []uint32{2, 8}) {
		t.Errorf("reception non lue : %v", got)
	}
	if got := uidsSous(t, c, RequeteListe{Boite: "envoye", Mots: Mots{Libelle: "Travail"}}); len(got) != 0 {
		t.Errorf("Travail parmi les envoyes : %v", got)
	}
	if got := uidsSous(t, c, RequeteListe{Mots: Mots{Recherche: "facture", Libelle: "Travail"}}); !reflect.DeepEqual(got, []uint32{3}) {
		t.Errorf("recherche sous Travail : %v", got)
	}
	if got := uidsSous(t, c, RequeteListe{Mots: Mots{Recherche: "facture", Libelle: `\Inbox`}}); len(got) != 0 {
		t.Errorf("recherche sous la reception : %v", got)
	}
	if got := uidsSous(t, c, RequeteListe{Chemin: []Filtre{{Axe: "annee", Valeur: "2024"}}, Mots: Mots{Libelle: "Factures"}}); !reflect.DeepEqual(got, []uint32{3}) {
		t.Errorf("chemin sous Factures : %v", got)
	}
	// Un message trouve dans le texte ne passe le filtre que s'il porte le
	// libelle : la selection remplace les mots, pas le libelle.
	sous := Mots{Recherche: "introuvable", Texte: true, Libelle: "Travail"}
	sous.Joindre(EnregistrerSelection([]uint32{1, 3}))
	if got := uidsSous(t, c, RequeteListe{Mots: sous}); !reflect.DeepEqual(got, []uint32{3}) {
		t.Errorf("selection sous Travail : %v", got)
	}
	// Le filtre par libelle n'est pas une recherche.
	if (Mots{Libelle: "Travail"}).Actif() {
		t.Error("un filtre par libelle seul passe pour une recherche")
	}
	// Le detail d'un bloc compte sous le meme filtre.
	d, err := c.DetailCarte(RequeteDetail{Chemin: []Filtre{{Axe: "expediteur", Valeur: "e@x.example"}}, Mots: Mots{Libelle: "Travail"}})
	if err != nil || d.Nombre != 2 || d.Taille != 500 {
		t.Errorf("detail sous Travail : %+v %v", d, err)
	}
}

// Un bloc envoye au Purgatoire sous un libelle n'emporte que les messages de
// ce libelle : ce que l'ecran montrait.
func TestBlocPurgatoireSousLibelle(t *testing.T) {
	c := boiteLibelles(t)
	chemin := []Filtre{{Axe: "expediteur", Valeur: "e@x.example"}}
	// Compte affiche different de ce que le filtre retient : refuse, rien ne part.
	if lot, err := c.EnvoyerBlocPurgatoire(RequeteBloc{Chemin: chemin, Nombre: 8, Taille: 3600, Mots: Mots{Libelle: "Travail"}}); err != nil || !lot.Ecart || lot.Nombre != 0 {
		t.Fatalf("bloc envoye avec le compte de toute la boite, sous un libelle : %+v %v", lot, err)
	}
	if got := uidsSous(t, c, RequeteListe{}); len(got) != 8 {
		t.Fatalf("messages partis malgre l'ecart : %v", got)
	}
	lot, err := c.EnvoyerBlocPurgatoire(RequeteBloc{Chemin: chemin, Nombre: 2, Taille: 500, Mots: Mots{Libelle: "Travail"}})
	if err != nil || lot.Nombre != 2 || lot.Taille != 500 {
		t.Fatalf("bloc sous Travail : %+v %v", lot, err)
	}
	if got := uidsSous(t, c, RequeteListe{}); !reflect.DeepEqual(got, []uint32{1, 4, 5, 6, 7, 8}) {
		t.Fatalf("reste dans la carte : %v", got)
	}
	// La liste des libelles suit : Travail et Factures restent, a zero.
	l, err := c.ListeLibelles("", "", Mots{})
	if err != nil {
		t.Fatal(err)
	}
	par := map[string]LigneLibelle{}
	for _, x := range l {
		par[x.Libelle] = x
	}
	if par["Travail"].Nombre != 0 || par["Factures"].Nombre != 0 || par[`\Inbox`].Nombre != 2 || len(l) != 9 {
		t.Fatalf("liste apres l'envoi : %+v", l)
	}
}

func TestListeLibelles(t *testing.T) {
	c := boiteLibelles(t)
	l, err := c.ListeLibelles("", "", Mots{})
	if err != nil {
		t.Fatal(err)
	}
	// Libelles du systeme dans l'ordre de la liste, puis ceux de
	// l'utilisateur par nom (accents plies), puis « sans libelle ». \Muted,
	// autre libelle du systeme, n'y est pas. Un message a deux libelles
	// compte sous les deux.
	voulu := []LigneLibelle{
		{`\Inbox`, 3, 1100}, {`\Sent`, 1, 500}, {`\Draft`, 1, 600}, {`\Starred`, 1, 700}, {`\Important`, 1, 700},
		{"Élan/Été", 1, 800}, {"Factures", 1, 300}, {"Travail", 2, 500},
		{LibelleSans, 2, 1100},
	}
	if !reflect.DeepEqual(l, voulu) {
		t.Fatalf("liste des libelles :\n%+v\nattendu :\n%+v", l, voulu)
	}
	// Chaque ligne compte ce que son filtre montre.
	for _, x := range l {
		n, taille, err := c.Total("", "", Mots{Libelle: x.Libelle})
		if err != nil || n != x.Nombre || taille != x.Taille {
			t.Errorf("ligne %q : %d / %d, le filtre montre %d / %d (%v)", x.Libelle, x.Nombre, x.Taille, n, taille, err)
		}
	}
	// Memes filtres que la carte : lecture, boite, recherche. Le filtre par
	// libelle de la requete, lui, est ignore : la liste sert a le choisir.
	nonLus, err := c.ListeLibelles("", "nonlu", Mots{Libelle: "Factures"})
	if err != nil {
		t.Fatal(err)
	}
	par := map[string]int{}
	for _, x := range nonLus {
		par[x.Libelle] = x.Nombre
	}
	if len(nonLus) != 9 || par[`\Inbox`] != 2 || par["Travail"] != 1 || par["Factures"] != 0 || par[`\Starred`] != 1 || par[LibelleSans] != 1 {
		t.Fatalf("libelles des non lus : %+v", nonLus)
	}
	cherche, err := c.ListeLibelles("", "", Mots{Recherche: "facture"})
	if err != nil {
		t.Fatal(err)
	}
	par = map[string]int{}
	for _, x := range cherche {
		par[x.Libelle] = x.Nombre
	}
	if par["Travail"] != 1 || par["Factures"] != 1 || par[`\Inbox`] != 0 || par[LibelleSans] != 0 {
		t.Fatalf("libelles sous recherche : %+v", cherche)
	}
	if _, err := c.ListeLibelles("ailleurs", "", Mots{}); err == nil {
		t.Fatal("boite inconnue acceptee")
	}
	// Boite vide : la seule ligne « sans libelle », a zero.
	vide, err := ouvrirTest(t).ListeLibelles("", "", Mots{})
	if err != nil || !reflect.DeepEqual(vide, []LigneLibelle{{LibelleSans, 0, 0}}) {
		t.Fatalf("liste d'une boite vide : %+v %v", vide, err)
	}
}

// Les libelles suivent la synchro : un libelle retire d'un message ne le
// retient plus.
func TestLibellesApresActualisation(t *testing.T) {
	c := boiteLibelles(t)
	if _, err := c.ActualiserDrapeaux([]imap.Message{{UID: 2, Lu: true, Libelles: []string{`\Inbox`}}, {UID: 4, Lu: true, Libelles: []string{"Travail"}}}); err != nil {
		t.Fatal(err)
	}
	if got := uidsSous(t, c, RequeteListe{Mots: Mots{Libelle: "Travail"}}); !reflect.DeepEqual(got, []uint32{3, 4}) {
		t.Fatalf("Travail apres actualisation : %v", got)
	}
	if got := uidsSous(t, c, RequeteListe{Mots: Mots{Libelle: LibelleSans}}); !reflect.DeepEqual(got, []uint32{7}) {
		t.Fatalf("sans libelle apres actualisation : %v", got)
	}
}
