package synchro

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

// boiteAvecIndesirables : la boite de test avec un message deja au courrier
// indesirable et un dans la boite d'envoi, synchronisee.
func boiteAvecIndesirables(t *testing.T) (*cache.Cache, *imaptest.Outlook) {
	t.Helper()
	c, o := cacheTest(t), outlookTest()
	jour := time.Date(2024, 3, 12, 10, 0, 0, 0, time.UTC)
	o.Dossier("Junk").Contenu = []imaptest.Message{{UID: 3, Taille: 60, Date: jour, De: "loto@spam.example", Objet: "gagnant"}}
	o.Dossiers = append(o.Dossiers, imaptest.DossierOutlook{Nom: "Outbox", Attributs: `\HasNoChildren`, UIDValidity: 17,
		Contenu: []imaptest.Message{{UID: 1, Taille: 50, Date: jour, Lu: true, De: "moi@outlook.example", Objet: "en attente"}}})
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	o.OublierCommandes()
	avant := pauseRefus
	pauseRefus = 0
	t.Cleanup(func() { pauseRefus = avant })
	return c, o
}

// Des messages choisis dans plusieurs dossiers partent au courrier
// indesirable : verifies un par un, deplaces, sortis du cache et du
// Purgatoire. Ce qui y est deja et la boite d'envoi ne bougent pas.
func TestIndesirablesDossiers(t *testing.T) {
	c, o := boiteAvecIndesirables(t)
	choisis := uidsDossier(t, c, "Inbox", "deux", "neuf")
	if _, err := c.EnvoyerPurgatoire(choisis[1:]); err != nil { // « neuf » est aussi au Purgatoire
		t.Fatal(err)
	}
	choisis = append(choisis, uidsDossier(t, c, "Sent", "reponse")...)
	choisis = append(choisis, uidsDossier(t, c, "Deleted", "jete")...)
	choisis = append(choisis, uidsDossier(t, c, "Junk", "gagnant")...)
	choisis = append(choisis, uidsDossier(t, c, "Outbox", "en attente")...)
	choisis = append(choisis, choisis[0], 4000000) // un doublon, un numero inconnu
	var s suiviEcriture
	b, err := MettreEnIndesirablesDossiers(context.Background(), c, optEcriture(t, o), choisis, 4, s.rappel)
	if err != nil {
		t.Fatal(err)
	}
	if b.Deplaces != 4 || b.Taille != 2000+9000+400+700 || b.Absents != 0 || b.Ambigus != 0 || b.Refuses != 0 {
		t.Errorf("bilan : %+v", b)
	}
	if want := []string{CorbeilleVerification, CorbeilleDeplacement}; !slices.Equal(s.etapes, want) || s.dernier[CorbeilleDeplacement] != [2]int{4, 4} {
		t.Errorf("avancement : %v %v", s.etapes, s.dernier)
	}
	if want := []string{`UID MOVE 7 "Junk"`, `UID MOVE 2,9 "Junk"`, `UID MOVE 4 "Junk"`}; !slices.Equal(o.Ecritures(), want) {
		t.Errorf("ecritures : %v, attendu %v", o.Ecritures(), want)
	}
	// Cote serveur : rien n'est supprime, tout est au courrier indesirable.
	if got := uidsServeur(o, "Inbox"); !slices.Equal(got, []uint32{1, 3, 5}) {
		t.Errorf("boite de reception : %v", got)
	}
	if n := len(uidsServeur(o, "Junk")); n != 5 {
		t.Errorf("courrier indesirable : %d messages, attendu 5", n)
	}
	if len(uidsServeur(o, "Sent")) != 0 || len(uidsServeur(o, "Deleted")) != 0 || len(uidsServeur(o, "Outbox")) != 1 {
		t.Errorf("envoyes, corbeille, boite d'envoi : %v %v %v", uidsServeur(o, "Sent"), uidsServeur(o, "Deleted"), uidsServeur(o, "Outbox"))
	}
	// Cote cache : partis de la carte et du Purgatoire.
	if got := parDossier(t, c); got["Inbox"] != 3 || got["Sent"] != 0 || got["Deleted"] != 0 || got["Junk"] != 1 || got["Outbox"] != 1 {
		t.Errorf("carte par dossier : %v", got)
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 0 {
		t.Errorf("purgatoire : %+v", e)
	}
	// La synchro suivante les retrouve au courrier indesirable.
	o.OublierCommandes()
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	if got := parDossier(t, c); got["Junk"] != 5 || got["Inbox"] != 3 {
		t.Errorf("apres synchro : %v", got)
	}
}

// Rien a deplacer (tout y est deja, ou vient de la boite d'envoi), ou un
// nombre qui ne correspond plus a l'affichage : aucune session, aucune
// ecriture.
func TestIndesirablesDossiersRienOuEcart(t *testing.T) {
	c, o := boiteAvecIndesirables(t)
	sessions := o.Sessions()
	fixes := append(uidsDossier(t, c, "Junk", "gagnant"), uidsDossier(t, c, "Outbox", "en attente")...)
	b, err := MettreEnIndesirablesDossiers(context.Background(), c, optEcriture(t, o), fixes, 0, nil)
	if err != nil || b.Deplaces != 0 {
		t.Fatalf("rien a deplacer : %+v %v", b, err)
	}
	if b, err = MettreEnIndesirablesDossiers(context.Background(), c, optEcriture(t, o), nil, 0, nil); err != nil || b.Deplaces != 0 {
		t.Fatalf("aucun message : %+v %v", b, err)
	}
	deux := uidsDossier(t, c, "Inbox", "deux", "neuf")
	if _, err = MettreEnIndesirablesDossiers(context.Background(), c, optEcriture(t, o), deux, 3, nil); !errors.Is(err, ErrEcartCorbeille) {
		t.Fatalf("ecart attendu : %v", err)
	}
	if o.Sessions() != sessions || len(o.Ecritures()) != 0 {
		t.Fatalf("%d sessions ouvertes, ecritures %v", o.Sessions()-sessions, o.Ecritures())
	}
}

// Verifications avant d'ecrire : message change ou parti, dossier renumerote.
func TestIndesirablesDossiersVerification(t *testing.T) {
	c, o := boiteAvecIndesirables(t)
	choisis := uidsDossier(t, c, "Inbox", "un", "deux", "neuf")
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("Inbox")
		for i := range d.Contenu {
			if d.Contenu[i].UID == 2 {
				d.Contenu[i].Date = d.Contenu[i].Date.Add(time.Hour) // un autre message porte cet UID
			}
		}
		d.Contenu = slices.DeleteFunc(d.Contenu, func(m imaptest.Message) bool { return m.UID == 9 }) // parti
	})
	b, err := MettreEnIndesirablesDossiers(context.Background(), c, optEcriture(t, o), choisis, 3, nil)
	if err != nil || b.Deplaces != 1 || b.Ambigus != 1 || b.Absents != 1 {
		t.Fatalf("bilan : %+v %v", b, err)
	}
	if want := []string{`UID MOVE 1 "Junk"`}; !slices.Equal(o.Ecritures(), want) {
		t.Fatalf("ecritures : %v", o.Ecritures())
	}
	// Dossier renumerote : rien ne part.
	o.OublierCommandes()
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").UIDValidity = 99 })
	if _, err = MettreEnIndesirablesDossiers(context.Background(), c, optEcriture(t, o), uidsDossier(t, c, "Inbox", "trois"), 1, nil); !errors.Is(err, ErrNumerotation) {
		t.Fatalf("numerotation : %v", err)
	}
	if len(o.Ecritures()) != 0 {
		t.Fatalf("ecritures dans un dossier renumerote : %v", o.Ecritures())
	}
}

// Le serveur a le dernier mot : pas de dossier d'attribut \Junk, ou un
// dossier devenu courrier indesirable depuis la synchro.
func TestIndesirablesDossiersRolesDuServeur(t *testing.T) {
	c, o := boiteAvecIndesirables(t)
	choisis := append(uidsDossier(t, c, "Inbox", "deux"), uidsDossier(t, c, "Archive", "acte")...)
	// Un dossier seulement nomme « Junk », sans l'attribut : pas de destination.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Junk").Attributs = `\HasNoChildren` })
	if _, err := MettreEnIndesirablesDossiers(context.Background(), c, optEcriture(t, o), choisis, 2, nil); !errors.Is(err, ErrIndesirablesAbsent) {
		t.Fatalf("destination absente : %v", err)
	}
	if len(o.Ecritures()) != 0 {
		t.Fatalf("ecritures sans destination : %v", o.Ecritures())
	}
	// Le dossier Archive est devenu le courrier indesirable du serveur : ses
	// messages y sont deja, ils ne bougent pas ; ceux des autres dossiers y vont.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Archive").Attributs = `\HasNoChildren \Junk` })
	b, err := MettreEnIndesirablesDossiers(context.Background(), c, optEcriture(t, o), choisis, 2, nil)
	if err != nil || b.Deplaces != 1 || b.Refuses != 1 {
		t.Fatalf("role change : %+v %v", b, err)
	}
	if want := []string{`UID MOVE 2 "Archive"`}; !slices.Equal(o.Ecritures(), want) {
		t.Fatalf("ecritures : %v", o.Ecritures())
	}
}

// Un message que le serveur refuse de deplacer est laisse en place, les
// autres partent.
func TestIndesirablesDossiersRefus(t *testing.T) {
	c, o := boiteAvecIndesirables(t)
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").RefusEcriture = map[uint32]bool{5: true} })
	b, err := MettreEnIndesirablesDossiers(context.Background(), c, optEcriture(t, o), uidsDossier(t, c, "Inbox", "un", "cinq", "neuf"), 3, nil)
	if err != nil || b.Deplaces != 2 || b.Refuses != 1 {
		t.Fatalf("bilan : %+v %v", b, err)
	}
	if got := uidsServeur(o, "Inbox"); !slices.Equal(got, []uint32{2, 3, 5}) {
		t.Fatalf("boite de reception : %v", got)
	}
	if got := parDossier(t, c); got["Inbox"] != 3 {
		t.Fatalf("carte : %v", got)
	}
}
