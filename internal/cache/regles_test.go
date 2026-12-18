package cache

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/imap"
)

func jourJuin(j int) time.Time { return time.Date(2024, 6, j, 9, 0, 0, 0, time.UTC) }

// Un expediteur bloque : seuls ses messages recus de la boite de reception,
// arrives depuis le blocage et hors Purgatoire, sont a deplacer.
func TestBloques(t *testing.T) {
	c, uids := boiteActions(t)
	// Un message de plus, range dans un autre dossier, plus recent que tout.
	archive, _, err := c.OuvrirDossier("Archive", "archive", 17)
	if err != nil {
		t.Fatal(err)
	}
	range_ := msg(1, "lettre@veepee.example", 70)
	range_.Objet, range_.Date = "Vente rangee", jourJuin(20)
	if err := c.EnregistrerDossier(archive, []imap.Message{range_}); err != nil {
		t.Fatal(err)
	}
	if b, err := c.Bloques(); err != nil || len(b) != 0 {
		t.Fatalf("bloques au depart : %+v %v", b, err)
	}
	if l, err := c.ABloquer(); err != nil || len(l) != 0 {
		t.Fatalf("a bloquer au depart : %+v %v", l, err)
	}

	// Blocage : l'adresse est rangee en minuscules ; un second blocage ne
	// change rien, la date du premier reste.
	if nouveau, err := c.Bloquer(" Lettre@Veepee.example ", "Veepee", jourJuin(5)); err != nil || !nouveau {
		t.Fatalf("blocage : %v %v", nouveau, err)
	}
	if nouveau, err := c.Bloquer("lettre@veepee.example", "Autre nom", jourJuin(1)); err != nil || nouveau {
		t.Fatalf("second blocage : %v %v", nouveau, err)
	}
	if nouveau, err := c.Bloquer("  ", "", jourJuin(1)); err != nil || nouveau {
		t.Fatalf("blocage d'une adresse vide : %v %v", nouveau, err)
	}
	if nouveau, err := c.Bloquer("info@shein.example", "Shein", jourJuin(1)); err != nil || !nouveau {
		t.Fatalf("blocage : %v %v", nouveau, err)
	}
	// L'adresse du compte, bloquee par megarde : ses messages envoyes ne
	// sont pas des messages recus.
	if _, err := c.Bloquer("moi@hotmail.example", "Moi", jourJuin(1)); err != nil {
		t.Fatal(err)
	}
	b, err := c.Bloques()
	want := []Bloque{
		{Adresse: "lettre@veepee.example", Nom: "Veepee", Depuis: jourJuin(5).Unix()},
		{Adresse: "info@shein.example", Nom: "Shein", Depuis: jourJuin(1).Unix()},
		{Adresse: "moi@hotmail.example", Nom: "Moi", Depuis: jourJuin(1).Unix()},
	}
	if err != nil || !reflect.DeepEqual(b, want) {
		t.Fatalf("bloques :\n%+v\nattendu :\n%+v (%v)", b, want, err)
	}

	// A deplacer : Veepee depuis le 5 (le message du 5 compris, pas celui du
	// 1er, ni celui qui est range dans Archive) ; Shein dans la boite de
	// reception (pas celui qui est deja au courrier indesirable).
	l, err := c.ABloquer()
	wantL := []MessagesBloques{
		{Adresse: "info@shein.example", UIDs: []uint32{uids["Promo"]}},
		{Adresse: "lettre@veepee.example", UIDs: trier(uids["Vente 2"], uids["Vente 3"])},
	}
	if err != nil || !reflect.DeepEqual(l, wantL) {
		t.Fatalf("a bloquer :\n%+v\nattendu :\n%+v (%v)", l, wantL, err)
	}
	// Un message au Purgatoire n'est pas deplace.
	if _, err := c.EnvoyerPurgatoire([]uint32{uids["Vente 2"]}); err != nil {
		t.Fatal(err)
	}
	if l, err = c.ABloquer(); err != nil || len(l) != 2 || !reflect.DeepEqual(l[1].UIDs, []uint32{uids["Vente 3"]}) {
		t.Fatalf("a bloquer, un message au Purgatoire : %+v %v", l, err)
	}
	// Debloque : plus rien pour lui.
	if etait, err := c.Debloquer("personne@nulle-part.example"); err != nil || etait {
		t.Fatalf("deblocage d'un inconnu : %v %v", etait, err)
	}
	if etait, err := c.Debloquer(" INFO@shein.example"); err != nil || !etait {
		t.Fatalf("deblocage : %v %v", etait, err)
	}
	if l, err = c.ABloquer(); err != nil || len(l) != 1 || l[0].Adresse != "lettre@veepee.example" {
		t.Fatalf("a bloquer apres deblocage : %+v %v", l, err)
	}
	if b, err = c.Bloques(); err != nil || len(b) != 2 {
		t.Fatalf("bloques apres deblocage : %+v %v", b, err)
	}
}

func trier(a, b uint32) []uint32 {
	if a > b {
		a, b = b, a
	}
	return []uint32{a, b}
}

// Le journal des blocages : par expediteur, le plus recent d'abord, borne.
func TestJournalBlocages(t *testing.T) {
	c, _ := boiteActions(t)
	if _, err := c.Bloquer("lettre@veepee.example", "Veepee", jourJuin(1)); err != nil {
		t.Fatal(err)
	}
	if j, err := c.JournalBlocages(10); err != nil || len(j) != 0 {
		t.Fatalf("journal vide : %+v %v", j, err)
	}
	if err := c.NoterBlocages(jourJuin(10), map[string]int{"lettre@veepee.example": 2, "info@shein.example": 1, "rien@nulle-part.example": 0}); err != nil {
		t.Fatal(err)
	}
	if err := c.NoterBlocages(jourJuin(11), map[string]int{"lettre@veepee.example": 3}); err != nil {
		t.Fatal(err)
	}
	// Deplacement partiel, non attribuable.
	if err := c.NoterBlocages(jourJuin(12), map[string]int{"": 4}); err != nil {
		t.Fatal(err)
	}
	if err := c.NoterBlocages(jourJuin(13), map[string]int{}); err != nil {
		t.Fatal(err)
	}
	j, err := c.JournalBlocages(10)
	want := []EntreeBlocage{
		{Date: jourJuin(12).Unix(), Adresse: "", Nombre: 4},
		{Date: jourJuin(11).Unix(), Adresse: "lettre@veepee.example", Nombre: 3},
		{Date: jourJuin(10).Unix(), Adresse: "lettre@veepee.example", Nombre: 2},
		{Date: jourJuin(10).Unix(), Adresse: "info@shein.example", Nombre: 1},
	}
	if err != nil || !reflect.DeepEqual(j, want) {
		t.Fatalf("journal :\n%+v\nattendu :\n%+v (%v)", j, want, err)
	}
	if j, err = c.JournalBlocages(2); err != nil || len(j) != 2 || j[1].Nombre != 3 {
		t.Fatalf("journal borne a la lecture : %+v %v", j, err)
	}
	// Le total par expediteur bloque.
	if b, err := c.Bloques(); err != nil || len(b) != 1 || b[0].Deplaces != 5 {
		t.Fatalf("total deplace : %+v %v", b, err)
	}
	// Le journal ne garde que les lignes les plus recentes.
	for i := 0; i < journalMax+5; i++ {
		if err := c.NoterBlocages(jourJuin(14).Add(time.Duration(i)*time.Minute), map[string]int{fmt.Sprintf("e%03d@x.example", i): 1}); err != nil {
			t.Fatal(err)
		}
	}
	if j, err = c.JournalBlocages(journalMax * 2); err != nil || len(j) != journalMax || j[0].Adresse != fmt.Sprintf("e%03d@x.example", journalMax+4) || j[journalMax-1].Adresse != "e005@x.example" {
		t.Fatalf("journal borne : %d lignes, premiere %+v, derniere %+v (%v)", len(j), j[0], j[len(j)-1], err)
	}
}

// Les plus gros expediteurs et leur suivi.
func TestLettres(t *testing.T) {
	c, uids := boiteActions(t)
	l, err := c.Lettres(10, "moi@hotmail.example")
	want := []Lettre{
		{Adresse: "lettre@veepee.example", Nom: "Veepee Ventes", Messages: 3, Taille: 6000, Dernier: jourJuin(9).Unix()},
		// Le message de Shein qui est au courrier indesirable ne compte pas.
		{Adresse: "info@shein.example", Nom: "Shein", Messages: 1, Taille: 400, Dernier: jourJuin(2).Unix()},
		{Adresse: "julien@gmail.example", Nom: "Julien", Messages: 1, Taille: 50, Dernier: jourJuin(3).Unix()},
	}
	if err != nil || !reflect.DeepEqual(l, want) {
		t.Fatalf("lettres :\n%+v\nattendu :\n%+v (%v)", l, want, err)
	}
	if l, err = c.Lettres(1, ""); err != nil || len(l) != 1 || l[0].Adresse != "lettre@veepee.example" {
		t.Fatalf("lettres bornees : %+v %v", l, err)
	}
	if l, err = c.Lettres(10, " Julien@Gmail.example"); err != nil || len(l) != 2 {
		t.Fatalf("sans l'adresse du compte : %+v %v", l, err)
	}

	// Ce que l'expediteur propose, puis une demande, puis une relecture :
	// chacun garde ce que l'autre a note.
	lu := jourJuin(15)
	if err := c.NoterDemande("info@shein.example", "lien", jourJuin(1)); err != nil {
		t.Fatal(err)
	}
	if err := c.NoterLettre(" Lettre@Veepee.example", "clic", "clic.veepee.example", false, lu); err != nil {
		t.Fatal(err)
	}
	if err := c.NoterDemande("LETTRE@veepee.example", "clic", jourJuin(4)); err != nil {
		t.Fatal(err)
	}
	if err := c.NoterLettre("lettre@veepee.example", "lien", "veepee.example", true, lu.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := c.NoterLettre("info@shein.example", "aucune", "", false, lu); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Bloquer("info@shein.example", "Shein", lu); err != nil {
		t.Fatal(err)
	}
	if l, err = c.Lettres(10, "moi@hotmail.example"); err != nil || len(l) != 3 {
		t.Fatalf("lettres : %+v %v", l, err)
	}
	// Depuis la demande du 4 : les messages du 5 et du 9.
	if v := l[0]; v.Methode != "lien" || v.Cible != "veepee.example" || !v.Ouvrable || v.LuLe != lu.Add(time.Hour).Unix() || v.DemandeLe != jourJuin(4).Unix() || v.Moyen != "clic" || v.Depuis != 2 || v.Bloque {
		t.Fatalf("veepee : %+v", v)
	}
	// Depuis la demande du 1er : le message du 2 (celui du courrier indesirable ne compte pas).
	if v := l[1]; v.Methode != "aucune" || v.Ouvrable || v.DemandeLe != jourJuin(1).Unix() || v.Moyen != "lien" || v.Depuis != 1 || !v.Bloque {
		t.Fatalf("shein : %+v", v)
	}
	if v := l[2]; v.Methode != "" || v.LuLe != 0 || v.DemandeLe != 0 || v.Depuis != 0 || v.Bloque {
		t.Fatalf("julien, jamais lu : %+v", v)
	}
	// Un message arrive a l'instant meme de la demande n'est pas « depuis ».
	if err := c.NoterDemande("lettre@veepee.example", "clic", jourJuin(5)); err != nil {
		t.Fatal(err)
	}
	if l, err = c.Lettres(10, ""); err != nil || l[0].Depuis != 1 {
		t.Fatalf("depuis une demande faite a l'heure d'un message : %+v %v", l[0], err)
	}
	// Noter une demande garde ce que l'expediteur propose.
	if v := l[0]; v.Methode != "lien" || v.Cible != "veepee.example" || !v.Ouvrable || v.DemandeLe != jourJuin(5).Unix() {
		t.Fatalf("offre perdue apres une demande : %+v", v)
	}
	if err := c.NoterDemande("lettre@veepee.example", "clic", jourJuin(4)); err != nil {
		t.Fatal(err)
	}
	// Un message au Purgatoire ne compte plus.
	if _, err := c.EnvoyerPurgatoire([]uint32{uids["Vente 3"]}); err != nil {
		t.Fatal(err)
	}
	if l, err = c.Lettres(10, ""); err != nil || l[0].Messages != 2 || l[0].Taille != 3000 || l[0].Depuis != 1 {
		t.Fatalf("veepee, un message au Purgatoire : %+v %v", l[0], err)
	}
}

// Les expediteurs nommes : dans l'ordre demande, avec leur message recu le
// plus recent.
func TestExpediteursNommes(t *testing.T) {
	c, uids := boiteActions(t)
	l, err := c.ExpediteursNommes([]string{"info@shein.example", " Lettre@Veepee.example", "inconnu@nulle-part.example", "lettre@veepee.example", "", "moi@hotmail.example", "julien@gmail.example"}, "Julien@gmail.example")
	want := []ExpediteurChoisi{
		{Adresse: "info@shein.example", Nom: "Shein", Messages: 2, Taille: 1000, Dernier: uids["Derniere chance"]},
		{Adresse: "lettre@veepee.example", Nom: "Veepee Ventes", Messages: 3, Taille: 6000, Dernier: uids["Vente 2"]},
		// moi@hotmail.example n'a que des messages envoyes ; julien est l'adresse a ecarter.
	}
	if err != nil || !reflect.DeepEqual(l, want) {
		t.Fatalf("expediteurs nommes :\n%+v\nattendu :\n%+v (%v)", l, want, err)
	}
	if l, err = c.ExpediteursNommes(nil, ""); err != nil || len(l) != 0 {
		t.Fatalf("aucune adresse : %+v %v", l, err)
	}
}

// Les regles sont gardees avec le Purgatoire : elles survivent a un cache
// refait.
func TestReglesDurables(t *testing.T) {
	d := t.TempDir()
	p, purg := filepath.Join(d, "cache.db"), filepath.Join(d, "purgatoire.db")
	c, err := OuvrirChemins(p, purg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Bloquer("lettre@veepee.example", "Veepee", jourJuin(5)); err != nil {
		t.Fatal(err)
	}
	if err := c.NoterBlocages(jourJuin(6), map[string]int{"lettre@veepee.example": 2}); err != nil {
		t.Fatal(err)
	}
	if err := c.NoterDemande("lettre@veepee.example", "clic", jourJuin(4)); err != nil {
		t.Fatal(err)
	}
	if err := c.Fermer(); err != nil {
		t.Fatal(err)
	}
	for _, suffixe := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(p + suffixe); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if c, err = OuvrirChemins(p, purg); err != nil {
		t.Fatal(err)
	}
	defer c.Fermer()
	b, err := c.Bloques()
	if err != nil || len(b) != 1 || b[0].Adresse != "lettre@veepee.example" || b[0].Depuis != jourJuin(5).Unix() || b[0].Deplaces != 2 {
		t.Fatalf("bloques apres un cache refait : %+v %v", b, err)
	}
	var demande int64
	if err := c.db.QueryRow("SELECT demande_le FROM purg.lettres WHERE adresse = 'lettre@veepee.example'").Scan(&demande); err != nil || demande != jourJuin(4).Unix() {
		t.Fatalf("suivi apres un cache refait : %d %v", demande, err)
	}
}

// Les expediteurs du courrier indesirable : ceux qui y ont le plus de
// messages d'abord, sous-dossiers compris, avec ce qu'ils y pesent et s'ils
// sont bloques ; le reste de la boite ne compte pas.
func TestExpediteursDuRole(t *testing.T) {
	c, _ := boiteActions(t)
	spam, _, err := c.OuvrirDossier("Junk", RoleIndesirables, 16)
	if err != nil {
		t.Fatal(err)
	}
	sous, _, err := c.OuvrirDossier("Junk/Vieux", RoleIndesirables, 19)
	if err != nil {
		t.Fatal(err)
	}
	m := func(uid uint32, de, nom string, taille int64) imap.Message {
		x := msg(uid, de, taille)
		x.NomDe, x.Objet, x.Date = nom, fmt.Sprintf("spam %d", uid), jourJuin(10)
		return x
	}
	// (Le message 1, de Shein, est deja dans ce dossier : 600 octets.)
	if err := c.EnregistrerDossier(spam, []imap.Message{
		m(2, "loto@spam.example", "Loto", 100),
		m(3, "loto@spam.example", "Loto", 200),
		m(4, "", "", 30),
		m(5, "lettre@veepee.example", "Veepee", 70),
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.EnregistrerDossier(sous, []imap.Message{m(1, "loto@spam.example", "Loto", 300)}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Bloquer("lettre@veepee.example", "Veepee", jourJuin(1)); err != nil {
		t.Fatal(err)
	}
	liste, autres, err := c.ExpediteursDuRole(RoleIndesirables, 10)
	want := []ExpediteurDuRole{
		{Adresse: "loto@spam.example", Nom: "Loto", Messages: 3, Taille: 600},
		{Adresse: "info@shein.example", Nom: "Shein", Messages: 1, Taille: 600},
		{Adresse: "lettre@veepee.example", Nom: "Veepee", Messages: 1, Taille: 70, Bloque: true},
		{Adresse: "", Messages: 1, Taille: 30},
	}
	if err != nil || autres != 0 || !reflect.DeepEqual(liste, want) {
		t.Fatalf("expediteurs du courrier indesirable : %+v, %d autres (%v)", liste, autres, err)
	}
	// La somme est ce que ContenuDuRole compte.
	contenu, err := c.ContenuDuRole(RoleIndesirables)
	if err != nil {
		t.Fatal(err)
	}
	var nombre int
	var taille int64
	for _, l := range contenu {
		nombre, taille = nombre+l.Nombre, taille+l.Taille
	}
	if nombre != 6 || taille != 1300 {
		t.Fatalf("contenu du courrier indesirable : %d messages, %d octets", nombre, taille)
	}
	// Borne : les plus gros d'abord, les autres comptes.
	if liste, autres, err = c.ExpediteursDuRole(RoleIndesirables, 2); err != nil || autres != 2 || !reflect.DeepEqual(liste, want[:2]) {
		t.Fatalf("liste bornee : %+v, %d autres (%v)", liste, autres, err)
	}
	// Un autre role : ses messages a lui.
	if liste, autres, err = c.ExpediteursDuRole(RoleEnvoyes, 10); err != nil || autres != 0 || len(liste) != 1 || liste[0].Adresse != "moi@hotmail.example" || liste[0].Messages != 1 {
		t.Fatalf("expediteurs des messages envoyes : %+v, %d autres (%v)", liste, autres, err)
	}
	if liste, autres, err = c.ExpediteursDuRole(RoleCorbeille, 10); err != nil || autres != 0 || len(liste) != 0 {
		t.Fatalf("corbeille vide : %+v, %d autres (%v)", liste, autres, err)
	}
}
