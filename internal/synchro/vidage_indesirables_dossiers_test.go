package synchro

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

// boiteAvecCourrierIndesirable : la boite de test avec trois messages au
// courrier indesirable, dont un dans un sous-dossier, synchronisee.
func boiteAvecCourrierIndesirable(t *testing.T) (*cache.Cache, *imaptest.Outlook) {
	t.Helper()
	c, o := cacheTest(t), outlookTest()
	j := time.Date(2024, 8, 1, 10, 0, 0, 0, time.UTC)
	o.Dossier("Junk").Attributs = `\HasChildren \Junk`
	o.Dossier("Junk").Contenu = []imaptest.Message{
		{UID: 3, Taille: 60, Date: j, De: "Loto <loto@spam.example>", Objet: "gagnant"},
		{UID: 4, Taille: 40, Date: j, De: "promo@y.example", Objet: "bloque"},
	}
	o.Dossiers = append(o.Dossiers, imaptest.DossierOutlook{Nom: "Junk/Vieux", Attributs: `\HasNoChildren`, UIDValidity: 18, Contenu: []imaptest.Message{
		{UID: 2, Taille: 20, Date: j, Lu: true, De: "loto@spam.example", Objet: "ancien gagnant"},
	}})
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	o.OublierCommandes()
	avant := pauseRefus
	pauseRefus = 0
	t.Cleanup(func() { pauseRefus = avant })
	return c, o
}

// Le courrier indesirable et ses sous-dossiers sont vides pour de bon : les
// messages que le cache connait, verifies un par un, et rien d'autre dans la
// boite.
func TestViderIndesirablesDossiers(t *testing.T) {
	c, o := boiteAvecCourrierIndesirable(t)
	if _, err := c.EnvoyerPurgatoire(uidsDossier(t, c, "Junk", "gagnant")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.EnvoyerPurgatoire(uidsDossier(t, c, "Inbox", "deux")); err != nil {
		t.Fatal(err)
	}
	// Arrive au courrier indesirable depuis la synchro : l'ecran ne l'a pas
	// compte.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("Junk")
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 50, Taille: 5, Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), De: "x@x.example", Objet: "tout neuf"})
	})
	o.OublierCommandes()
	var s suiviEcriture
	b, err := ViderIndesirablesDossiers(context.Background(), c, optEcriture(t, o), 3, s.rappel)
	if err != nil {
		t.Fatal(err)
	}
	if b.Deplaces != 3 || b.Taille != 60+40+20 || b.Absents+b.Ambigus+b.Refuses != 0 {
		t.Errorf("bilan : %+v", b)
	}
	if want := []string{CorbeilleVerification, CorbeilleSuppression}; !slices.Equal(s.etapes, want) || s.dernier[CorbeilleSuppression] != [2]int{3, 3} {
		t.Errorf("etapes %v, avancement %v", s.etapes, s.dernier)
	}
	want := []string{`UID STORE 3:4 +FLAGS.SILENT (\Deleted)`, `UID EXPUNGE 3:4`, `UID STORE 2 +FLAGS.SILENT (\Deleted)`, `UID EXPUNGE 2`}
	if !slices.Equal(o.Ecritures(), want) {
		t.Errorf("ecritures : %v, attendu %v", o.Ecritures(), want)
	}
	// Aucune ecriture hors du courrier indesirable : chaque dossier ouvert en
	// ecriture est ce dossier ou l'un de ses sous-dossiers.
	for _, cmd := range o.Commandes() {
		if strings.HasPrefix(cmd, "SELECT ") && !strings.HasPrefix(cmd, `SELECT "Junk`) {
			t.Errorf("dossier hors courrier indesirable ouvert en ecriture : %s", cmd)
		}
	}
	// Le message arrive entre-temps est toujours la ; le reste de la boite,
	// corbeille comprise, n'a pas bouge.
	if got := uidsServeur(o, "Junk"); !slices.Equal(got, []uint32{50}) {
		t.Errorf("courrier indesirable : %v", got)
	}
	if got := uidsServeur(o, "Junk/Vieux"); len(got) != 0 {
		t.Errorf("sous-dossier du courrier indesirable : %v", got)
	}
	if n := len(uidsServeur(o, "Inbox")) + len(uidsServeur(o, "Sent")) + len(uidsServeur(o, "Archive")) + len(uidsServeur(o, "Projets/Maison")) + len(uidsServeur(o, "Deleted")); n != 9 {
		t.Errorf("%d messages hors courrier indesirable, attendu 9", n)
	}
	// Cache : le courrier indesirable est vide, le Purgatoire ne garde que
	// le message de la boite de reception.
	if got := parDossier(t, c); got["Junk"] != 0 || got["Junk/Vieux"] != 0 || got["Inbox"] != 4 || got["Deleted"] != 1 {
		t.Errorf("carte par dossier : %v", got)
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 1 || e.TotalNombre != 9 {
		t.Errorf("purgatoire : %+v", e)
	}
	// Courrier indesirable deja vide (dans le cache) : rien a faire.
	avant := o.Sessions()
	if b, err := ViderIndesirablesDossiers(context.Background(), c, optEcriture(t, o), 0, nil); err != nil || b.Deplaces != 0 || o.Sessions() != avant {
		t.Errorf("courrier indesirable vide : %+v %v", b, err)
	}
}

// La corbeille ne se vide pas par cette voie, ni le courrier indesirable par
// celle de la corbeille.
func TestViderIndesirablesNeTouchePasLaCorbeille(t *testing.T) {
	c, o := boiteAvecCourrierIndesirable(t)
	if b, err := ViderCorbeilleDossiers(context.Background(), c, optEcriture(t, o), 1, nil); err != nil || b.Deplaces != 1 {
		t.Fatalf("vidage de la corbeille : %+v %v", b, err)
	}
	if got := len(uidsServeur(o, "Junk")) + len(uidsServeur(o, "Junk/Vieux")); got != 3 {
		t.Errorf("le vidage de la corbeille a touche au courrier indesirable : %d messages restants", got)
	}
	c2, o2 := boiteAvecCourrierIndesirable(t)
	if b, err := ViderIndesirablesDossiers(context.Background(), c2, optEcriture(t, o2), 3, nil); err != nil || b.Deplaces != 3 {
		t.Fatalf("vidage du courrier indesirable : %+v %v", b, err)
	}
	if got := uidsServeur(o2, "Deleted"); !slices.Equal(got, []uint32{7}) {
		t.Errorf("le vidage du courrier indesirable a touche a la corbeille : %v", got)
	}
}

func TestViderIndesirablesDossiersGardeFous(t *testing.T) {
	// Ecart avec le nombre affiche : rien.
	c, o := boiteAvecCourrierIndesirable(t)
	if _, err := ViderIndesirablesDossiers(context.Background(), c, optEcriture(t, o), 2, nil); !errors.Is(err, ErrEcartCorbeille) || len(o.Ecritures()) != 0 {
		t.Errorf("ecart : %v, ecritures %v", err, o.Ecritures())
	}
	// Le serveur ne designe plus de courrier indesirable : rien.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Junk").Attributs = `\HasChildren` })
	if _, err := ViderIndesirablesDossiers(context.Background(), c, optEcriture(t, o), 3, nil); !errors.Is(err, ErrIndesirablesAbsent) || len(o.Ecritures()) != 0 {
		t.Errorf("courrier indesirable absent : %v, ecritures %v", err, o.Ecritures())
	}
	if got := len(uidsServeur(o, "Junk")) + len(uidsServeur(o, "Junk/Vieux")); got != 3 {
		t.Errorf("courrier indesirable : %d messages", got)
	}
	// Le courrier indesirable a change de dossier sur le serveur : l'ancien
	// n'est pas vide, meme si le cache le prend encore pour tel.
	c2, o2 := boiteAvecCourrierIndesirable(t)
	o2.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("Junk").Attributs = `\HasChildren`
		o.Dossiers = append(o.Dossiers, imaptest.DossierOutlook{Nom: "Pourriel", Attributs: `\HasNoChildren \Junk`, UIDValidity: 41})
	})
	b, err := ViderIndesirablesDossiers(context.Background(), c2, optEcriture(t, o2), 3, nil)
	if err != nil || b.Deplaces != 0 || b.Refuses != 3 || len(o2.Ecritures()) != 0 {
		t.Errorf("dossier qui n'est plus le courrier indesirable : %+v %v, ecritures %v", b, err, o2.Ecritures())
	}
	// Message different sous le meme numero : il n'est pas supprime a tort,
	// les autres le sont.
	c3, o3 := boiteAvecCourrierIndesirable(t)
	o3.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("Junk").Contenu[0].Date = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	})
	b, err = ViderIndesirablesDossiers(context.Background(), c3, optEcriture(t, o3), 3, nil)
	if err != nil || b.Deplaces != 2 || b.Ambigus != 1 {
		t.Errorf("message different : %+v %v, ecritures %v", b, err, o3.Ecritures())
	}
	if got := uidsServeur(o3, "Junk"); !slices.Equal(got, []uint32{3}) {
		t.Errorf("le message different devait rester seul : %v", got)
	}
	// Numerotation changee : rien.
	c4, o4 := boiteAvecCourrierIndesirable(t)
	o4.Modifier(func(o *imaptest.Outlook) { o.Dossier("Junk").UIDValidity = 77 })
	if _, err := ViderIndesirablesDossiers(context.Background(), c4, optEcriture(t, o4), 3, nil); !errors.Is(err, ErrNumerotation) || len(o4.Ecritures()) != 0 {
		t.Errorf("numerotation : %v, ecritures %v", err, o4.Ecritures())
	}
	// Un message que le serveur refuse de supprimer reste, les autres
	// partent.
	c5, o5 := boiteAvecCourrierIndesirable(t)
	o5.Modifier(func(o *imaptest.Outlook) { o.Dossier("Junk").RefusEcriture = map[uint32]bool{4: true} })
	b, err = ViderIndesirablesDossiers(context.Background(), c5, optEcriture(t, o5), 3, nil)
	if err != nil || b.Deplaces != 2 || b.Refuses != 1 {
		t.Errorf("refus du serveur : %+v %v", b, err)
	}
	if got := uidsServeur(o5, "Junk"); !slices.Equal(got, []uint32{4}) {
		t.Errorf("le message refuse devait rester seul : %v", got)
	}
}
