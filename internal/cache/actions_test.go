package cache

import (
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/imap"
)

// boiteActions : trois dossiers, des expediteurs qui se repetent, un message
// envoye.
func boiteActions(t *testing.T) (*Cache, map[string]uint32) {
	t.Helper()
	c := ouvrirTest(t)
	inbox, _, _ := c.OuvrirDossier("Inbox", "reception", 14)
	envoyes, _, _ := c.OuvrirDossier("Sent", RoleEnvoyes, 15)
	spam, _, _ := c.OuvrirDossier("Junk", "indesirables", 16)
	jour := func(j int) time.Time { return time.Date(2024, 6, j, 9, 0, 0, 0, time.UTC) }
	m := func(uid uint32, de, nom, objet string, taille int64, j int) imap.Message {
		x := msg(uid, de, taille)
		x.NomDe, x.Objet, x.Date = nom, objet, jour(j)
		return x
	}
	if err := c.EnregistrerDossier(inbox, []imap.Message{
		m(1, "lettre@veepee.example", "Veepee", "Vente 1", 1000, 1),
		m(2, "lettre@veepee.example", "Veepee Ventes", "Vente 2", 2000, 9),
		m(3, "lettre@veepee.example", "Veepee", "Vente 3", 3000, 5),
		m(4, "info@shein.example", "Shein", "Promo", 400, 2),
		m(5, "julien@gmail.example", "Julien", "Dimanche", 50, 3),
	}); err != nil {
		t.Fatal(err)
	}
	moi := m(1, "moi@hotmail.example", "Moi", "Re: Dimanche", 5, 4)
	moi.Destinataires = []string{"julien@gmail.example"}
	if err := c.EnregistrerDossier(envoyes, []imap.Message{moi}); err != nil {
		t.Fatal(err)
	}
	if err := c.EnregistrerDossier(spam, []imap.Message{m(1, "info@shein.example", "Shein", "Derniere chance", 600, 8)}); err != nil {
		t.Fatal(err)
	}
	uids := map[string]uint32{}
	idx, err := c.IndexListe(RequeteListe{Tri: "taille"})
	if err != nil {
		t.Fatal(err)
	}
	lignes, err := c.Lignes(idx.UIDs)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lignes {
		uids[l.Objet] = l.UID
	}
	if len(uids) != 7 {
		t.Fatalf("messages : %+v", uids)
	}
	return c, uids
}

// Les messages choisis sont ranges par dossier, chacun avec son UID IMAP et
// de quoi le verifier ; doublons et numeros inconnus ne comptent pas.
func TestCiblesParUIDs(t *testing.T) {
	c, uids := boiteActions(t)
	choisis := []uint32{uids["Vente 3"], uids["Vente 1"], uids["Re: Dimanche"], uids["Derniere chance"], uids["Vente 1"], 4000000}
	ds, err := c.CiblesParUIDs(choisis)
	if err != nil {
		t.Fatal(err)
	}
	var vu []string
	for _, l := range ds {
		var u []string
		for _, x := range l.Cibles {
			if x.UID == 0 || x.GmMsgID == 0 || x.Taille == 0 || x.Date == 0 {
				t.Errorf("cible incomplete : %+v", x)
			}
			u = append(u, string(rune('0'+x.UIDIMAP)))
		}
		vu = append(vu, l.Dossier.Nom+":"+l.Dossier.Role+":"+strings.Join(u, ","))
		if l.Dossier.ID == 0 || l.Dossier.UIDValidity == 0 {
			t.Errorf("dossier incomplet : %+v", l.Dossier)
		}
	}
	if got := strings.Join(vu, " "); got != "Inbox:reception:1,3 Junk:indesirables:1 Sent:envoyes:1" {
		t.Fatalf("cibles : %q", got)
	}
	// La cible porte l'identite du message du cache.
	for _, l := range ds {
		if l.Dossier.Nom == "Inbox" && (l.Cibles[0].UID != uids["Vente 1"] || l.Cibles[0].GmMsgID != IdentifiantStable("Inbox", 14, 1)) {
			t.Errorf("premiere cible de la boite de reception : %+v", l.Cibles[0])
		}
	}
	for _, vide := range [][]uint32{nil, {4000000}} {
		if ds, err := c.CiblesParUIDs(vide); err != nil || len(ds) != 0 {
			t.Fatalf("aucune cible attendue : %+v %v", ds, err)
		}
	}
	// Au-dela d'un lot SQL.
	beaucoup := make([]uint32, 0, 3*lotSQL)
	for i := 0; i < 3*lotSQL; i++ {
		beaucoup = append(beaucoup, uint32(5000000+i))
	}
	beaucoup = append(beaucoup, uids["Promo"])
	if ds, err := c.CiblesParUIDs(beaucoup); err != nil || len(ds) != 1 || len(ds[0].Cibles) != 1 {
		t.Fatalf("grand lot : %+v %v", ds, err)
	}
}

// Les expediteurs des messages recus choisis : ceux qui ont le plus de
// messages choisis d'abord, avec tout ce que la carte montre d'eux et leur
// message le plus recent.
func TestExpediteursDe(t *testing.T) {
	c, uids := boiteActions(t)
	choisis := []uint32{uids["Vente 1"], uids["Vente 3"], uids["Promo"], uids["Re: Dimanche"], uids["Dimanche"]}
	liste, autres, err := c.ExpediteursDe(choisis, 10, "")
	if err != nil || autres != 0 || len(liste) != 3 {
		t.Fatalf("expediteurs : %+v, %d autres, %v", liste, autres, err)
	}
	v := liste[0]
	if v.Adresse != "lettre@veepee.example" || v.Messages != 3 || v.Taille != 6000 || v.Dernier != uids["Vente 2"] || !strings.HasPrefix(v.Nom, "Veepee") {
		t.Fatalf("premier expediteur : %+v", v)
	}
	// A egalite, par adresse ; le message envoye n'a pas d'expediteur dont se desabonner.
	if liste[1].Adresse != "info@shein.example" || liste[2].Adresse != "julien@gmail.example" {
		t.Fatalf("ordre : %+v", liste)
	}
	// Tout ce que la carte montre de l'expediteur, courrier indesirable
	// compris ; son message le plus recent, quel que soit le dossier.
	if s := liste[1]; s.Messages != 2 || s.Taille != 1000 || s.Dernier != uids["Derniere chance"] {
		t.Fatalf("shein : %+v", s)
	}
	// Limite : les suivants sont comptes.
	if liste, autres, err = c.ExpediteursDe(choisis, 1, ""); err != nil || len(liste) != 1 || autres != 2 || liste[0].Adresse != "lettre@veepee.example" {
		t.Fatalf("limite : %+v, %d autres, %v", liste, autres, err)
	}
	// Un message de l'expediteur au Purgatoire ne compte plus dans la carte.
	if _, err := c.EnvoyerPurgatoire([]uint32{uids["Vente 2"]}); err != nil {
		t.Fatal(err)
	}
	if liste, _, err = c.ExpediteursDe(choisis, 1, ""); err != nil || liste[0].Messages != 2 || liste[0].Taille != 4000 || liste[0].Dernier != uids["Vente 2"] {
		t.Fatalf("avec un message au Purgatoire : %+v %v", liste, err)
	}
	// L'adresse du compte n'est pas un expediteur dont se desabonner.
	if liste, autres, err = c.ExpediteursDe(choisis, 10, "Julien@Gmail.example"); err != nil || len(liste) != 2 || autres != 0 || liste[1].Adresse != "info@shein.example" {
		t.Fatalf("sans l'adresse du compte : %+v %v", liste, err)
	}
	// Un message de l'expediteur range dans les envoyes, meme plus recent,
	// n'est pas celui qu'on lit pour se desabonner.
	envoyes, _, err := c.OuvrirDossier("Sent", RoleEnvoyes, 15)
	if err != nil {
		t.Fatal(err)
	}
	range_ := msg(2, "info@shein.example", 70)
	range_.Objet, range_.Date = "Range dans les envoyes", time.Date(2024, 6, 20, 9, 0, 0, 0, time.UTC)
	if err := c.EnregistrerDossier(envoyes, []imap.Message{range_}); err != nil {
		t.Fatal(err)
	}
	if liste, _, err = c.ExpediteursDe([]uint32{uids["Promo"]}, 10, ""); err != nil || len(liste) != 1 || liste[0].Dernier != uids["Derniere chance"] {
		t.Fatalf("dernier message recu de l'expediteur : %+v %v", liste, err)
	}
	for _, vide := range [][]uint32{nil, {uids["Re: Dimanche"]}, {4000000}} {
		if liste, autres, err := c.ExpediteursDe(vide, 10, ""); err != nil || len(liste) != 0 || autres != 0 {
			t.Fatalf("aucun expediteur attendu : %+v %d %v", liste, autres, err)
		}
	}
}
