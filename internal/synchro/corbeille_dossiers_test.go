package synchro

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

// boiteSynchronisee : la boite Outlook de test, deja dans le cache, avec au
// Purgatoire les messages nommes (dossier -> objets).
func boiteSynchronisee(t *testing.T, purgatoire map[string][]string) (*cache.Cache, *imaptest.Outlook) {
	t.Helper()
	c, o := cacheTest(t), outlookTest()
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	for dossier, objets := range purgatoire {
		if _, err := c.EnvoyerPurgatoire(uidsDossier(t, c, dossier, objets...)); err != nil {
			t.Fatal(err)
		}
	}
	o.OublierCommandes()
	avant := pauseRefus
	pauseRefus = 0
	t.Cleanup(func() { pauseRefus = avant })
	return c, o
}

// suiviEcriture : avancement recu pendant une ecriture.
type suiviEcriture struct {
	etapes  []string
	dernier map[string][2]int // etape -> faits, total
}

func (s *suiviEcriture) rappel(etape string, faits, total int) {
	if n := len(s.etapes); n == 0 || s.etapes[n-1] != etape {
		s.etapes = append(s.etapes, etape)
	}
	if s.dernier == nil {
		s.dernier = map[string][2]int{}
	}
	s.dernier[etape] = [2]int{faits, total}
}

func optEcriture(t *testing.T, o *imaptest.Outlook) OptionsDossiers {
	return OptionsDossiers{
		Adresse:   "moi@outlook.example",
		Jeton:     func(context.Context) (string, error) { return jetonTest, nil },
		Connecter: func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil },
	}
}

// uidsServeur : UID des messages d'un dossier de la fausse boite.
func uidsServeur(o *imaptest.Outlook, nom string) []uint32 {
	var out []uint32
	o.Modifier(func(o *imaptest.Outlook) {
		for _, m := range o.Dossier(nom).Contenu {
			out = append(out, m.UID)
		}
	})
	return out
}

func TestCorbeilleDossiers(t *testing.T) {
	c, o := boiteSynchronisee(t, map[string][]string{"Inbox": {"deux", "neuf"}, "Sent": {"reponse"}, "Deleted": {"jete"}})
	var s suiviEcriture
	// La corbeille est nommee mais ne compte pas : ses messages y sont deja.
	b, err := MettreALaCorbeilleDossiers(context.Background(), c, optEcriture(t, o), []string{"Inbox", "Sent", "Deleted"}, 3, s.rappel)
	if err != nil {
		t.Fatal(err)
	}
	if b.Deplaces != 3 || b.Taille != 2000+9000+400 || b.Absents != 0 || b.Ambigus != 0 || b.Refuses != 0 {
		t.Errorf("bilan : %+v", b)
	}
	if want := []string{CorbeilleVerification, CorbeilleDeplacement}; !slices.Equal(s.etapes, want) {
		t.Errorf("etapes : %v", s.etapes)
	}
	if s.dernier[CorbeilleVerification] != [2]int{3, 3} || s.dernier[CorbeilleDeplacement] != [2]int{3, 3} {
		t.Errorf("avancement : %v", s.dernier)
	}
	if want := []string{`UID MOVE 2,9 "Deleted"`, `UID MOVE 4 "Deleted"`}; !slices.Equal(o.Ecritures(), want) {
		t.Errorf("ecritures : %v, attendu %v", o.Ecritures(), want)
	}
	// Cote serveur : les messages ont change de dossier, rien n'est supprime.
	if got := uidsServeur(o, "Inbox"); !slices.Equal(got, []uint32{1, 3, 5}) {
		t.Errorf("boite de reception : %v", got)
	}
	if got := uidsServeur(o, "Sent"); len(got) != 0 {
		t.Errorf("envoyes : %v", got)
	}
	if got := uidsServeur(o, "Deleted"); len(got) != 4 {
		t.Errorf("corbeille : %v", got)
	}
	// Cote cache : partis de la carte et du Purgatoire ; celui qui etait deja
	// a la corbeille y reste, toujours au Purgatoire.
	if got := parDossier(t, c); got["Inbox"] != 3 || got["Sent"] != 0 {
		t.Errorf("carte par dossier : %v", got)
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 1 || e.TotalNombre != 6 {
		t.Errorf("purgatoire : %+v", e)
	}
	// La synchro suivante retrouve les messages dans la corbeille.
	o.OublierCommandes()
	bs, _, err := lancerDossiers(t, c, o, OptionsDossiers{})
	if err != nil {
		t.Fatal(err)
	}
	if bs.Lus != 3 || bs.Total != 9 {
		t.Errorf("synchro apres corbeille : %+v", bs)
	}
	if got := parDossier(t, c); got["Deleted"] != 3 || got["Inbox"] != 3 {
		t.Errorf("carte apres synchro : %v", got)
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 1 || e.TotalNombre != 9 {
		t.Errorf("purgatoire apres synchro : %+v", e)
	}
}

// Seuls les dossiers coches partent ; le reste du Purgatoire ne bouge pas.
func TestCorbeilleDossiersChoisis(t *testing.T) {
	c, o := boiteSynchronisee(t, map[string][]string{"Inbox": {"deux", "neuf"}, "Sent": {"reponse"}, "Projets/Maison": {"devis"}})
	b, err := MettreALaCorbeilleDossiers(context.Background(), c, optEcriture(t, o), []string{"Projets/Maison", "Sent"}, 2, nil)
	if err != nil || b.Deplaces != 2 {
		t.Fatalf("bilan %+v, erreur %v", b, err)
	}
	if got := uidsServeur(o, "Inbox"); len(got) != 5 {
		t.Errorf("boite de reception touchee : %v", got)
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 2 {
		t.Errorf("purgatoire : %+v", e)
	}
	for _, cmd := range o.Commandes() {
		if strings.Contains(cmd, `"Inbox"`) {
			t.Errorf("dossier non coche ouvert : %s", cmd)
		}
	}
	// Aucun dossier coche : rien a faire, pas meme une connexion.
	avant := o.Sessions()
	if b, err := MettreALaCorbeilleDossiers(context.Background(), c, optEcriture(t, o), nil, 0, nil); err != nil || b.Deplaces != 0 || o.Sessions() != avant {
		t.Errorf("sans dossier : %+v %v, %d sessions de plus", b, err, o.Sessions()-avant)
	}
}

func TestCorbeilleDossiersEcart(t *testing.T) {
	c, o := boiteSynchronisee(t, map[string][]string{"Inbox": {"deux", "neuf"}})
	avant := o.Sessions()
	_, err := MettreALaCorbeilleDossiers(context.Background(), c, optEcriture(t, o), []string{"Inbox"}, 3, nil)
	if !errors.Is(err, ErrEcartCorbeille) {
		t.Fatalf("erreur : %v", err)
	}
	if o.Sessions() != avant || len(o.Ecritures()) != 0 {
		t.Errorf("le serveur a ete contacte malgre l'ecart")
	}
}

// Messages qui ne sont plus ce que le cache connait : absent (deja parti),
// ou autre message sous le meme UID (date differente).
func TestCorbeilleDossiersVerification(t *testing.T) {
	c, o := boiteSynchronisee(t, map[string][]string{"Inbox": {"deux", "cinq", "neuf"}})
	o.Modifier(func(o *imaptest.Outlook) {
		boite := o.Dossier("Inbox")
		boite.Contenu = slices.DeleteFunc(boite.Contenu, func(m imaptest.Message) bool { return m.UID == 2 })
		for i := range boite.Contenu {
			switch boite.Contenu[i].UID {
			case 5:
				boite.Contenu[i].Date = boite.Contenu[i].Date.Add(time.Hour)
			case 9:
				boite.Contenu[i].Taille += 37 // taille estimee autrement : la date fait foi
			}
		}
	})
	b, err := MettreALaCorbeilleDossiers(context.Background(), c, optEcriture(t, o), []string{"Inbox"}, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Deplaces != 1 || b.Absents != 1 || b.Ambigus != 1 || b.Refuses != 0 {
		t.Errorf("bilan : %+v", b)
	}
	if want := []string{`UID MOVE 9 "Deleted"`}; !slices.Equal(o.Ecritures(), want) {
		t.Errorf("ecritures : %v", o.Ecritures())
	}
	// L'absent a quitte le cache ; le douteux reste dans la boite et au
	// Purgatoire.
	lignes := lignesDossier(t, c, "Inbox")
	if _, ok := lignes["deux"]; ok {
		t.Error("message absent encore en cache")
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 1 {
		t.Errorf("purgatoire : %+v", e)
	}
	if got := uidsServeur(o, "Inbox"); !slices.Equal(got, []uint32{1, 3, 5}) {
		t.Errorf("boite de reception : %v", got)
	}
}

func TestCorbeilleDossiersNumerotation(t *testing.T) {
	c, o := boiteSynchronisee(t, map[string][]string{"Archive": {"acte"}, "Inbox": {"deux"}})
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").UIDValidity = 99 })
	b, err := MettreALaCorbeilleDossiers(context.Background(), c, optEcriture(t, o), []string{"Archive", "Inbox"}, 2, nil)
	if !errors.Is(err, ErrNumerotation) {
		t.Fatalf("erreur : %v", err)
	}
	// Tout est verifie avant la premiere ecriture : rien n'est parti, meme
	// du dossier dont la numerotation etait bonne.
	if b.Deplaces != 0 || len(o.Ecritures()) != 0 {
		t.Errorf("bilan %+v, ecritures %v", b, o.Ecritures())
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 2 {
		t.Errorf("purgatoire : %+v", e)
	}
}

// Refus du serveur : le lot est rejoue, coupe, et seul le message refuse
// reste ; si tout est refuse, l'operation s'arrete sur l'erreur du serveur.
func TestCorbeilleDossiersRefus(t *testing.T) {
	c, o := boiteSynchronisee(t, map[string][]string{"Inbox": {"deux", "cinq", "neuf"}})
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").RefusEcriture = map[uint32]bool{5: true} })
	b, err := MettreALaCorbeilleDossiers(context.Background(), c, optEcriture(t, o), []string{"Inbox"}, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Deplaces != 2 || b.Refuses != 1 {
		t.Errorf("bilan : %+v", b)
	}
	if got := uidsServeur(o, "Inbox"); !slices.Equal(got, []uint32{1, 3, 5}) {
		t.Errorf("boite de reception : %v", got)
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 1 {
		t.Errorf("purgatoire : %+v", e)
	}

	c2, o2 := boiteSynchronisee(t, map[string][]string{"Inbox": {"deux", "neuf"}})
	o2.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").RefusEcriture = map[uint32]bool{2: true, 9: true} })
	b, err = MettreALaCorbeilleDossiers(context.Background(), c2, optEcriture(t, o2), []string{"Inbox"}, 2, nil)
	var es *imap.ErreurServeur
	if !errors.As(err, &es) || b.Deplaces != 0 {
		t.Fatalf("bilan %+v, erreur %v", b, err)
	}
	if e, _ := c2.EtatDuPurgatoire(); e.Nombre != 2 {
		t.Errorf("purgatoire : %+v", e)
	}
	// Dossier que le serveur n'ouvre pas en ecriture : laisse en place.
	c3, o3 := boiteSynchronisee(t, map[string][]string{"Inbox": {"deux"}, "Sent": {"reponse"}})
	o3.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").RefusSelect = true })
	b, err = MettreALaCorbeilleDossiers(context.Background(), c3, optEcriture(t, o3), []string{"Inbox", "Sent"}, 2, nil)
	if err != nil || b.Deplaces != 1 || b.Refuses != 1 {
		t.Errorf("dossier refuse : %+v %v", b, err)
	}
}

// Le serveur a le dernier mot sur le role des dossiers : rien ne part d'un
// dossier devenu corbeille, un dossier disparu n'a plus de messages, et sans
// corbeille rien n'est tente.
func TestCorbeilleDossiersRolesDuServeur(t *testing.T) {
	c, o := boiteSynchronisee(t, map[string][]string{"Projets/Maison": {"devis"}, "Archive": {"acte"}, "Inbox": {"deux"}})
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("Projets/Maison").Attributs = `\HasNoChildren \Trash`
		o.Dossiers = slices.DeleteFunc(o.Dossiers, func(d imaptest.DossierOutlook) bool { return d.Nom == "Archive" })
	})
	b, err := MettreALaCorbeilleDossiers(context.Background(), c, optEcriture(t, o), []string{"Projets/Maison", "Archive", "Inbox"}, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Deplaces != 1 || b.Refuses != 1 || b.Absents != 1 {
		t.Errorf("bilan : %+v", b)
	}
	if want := []string{`UID MOVE 2 "Deleted"`}; !slices.Equal(o.Ecritures(), want) {
		t.Errorf("ecritures : %v", o.Ecritures())
	}
	if got := uidsServeur(o, "Projets/Maison"); len(got) != 1 {
		t.Errorf("dossier devenu corbeille touche : %v", got)
	}

	c2, o2 := boiteSynchronisee(t, map[string][]string{"Inbox": {"deux"}})
	o2.Modifier(func(o *imaptest.Outlook) { o.Dossier("Deleted").Attributs = `\HasNoChildren` })
	if _, err := MettreALaCorbeilleDossiers(context.Background(), c2, optEcriture(t, o2), []string{"Inbox"}, 1, nil); !errors.Is(err, ErrCorbeilleAbsente) {
		t.Errorf("sans corbeille : %v", err)
	}
	if len(o2.Ecritures()) != 0 {
		t.Errorf("ecritures sans corbeille : %v", o2.Ecritures())
	}
}

func TestCorbeilleDossiersJetonEtReseau(t *testing.T) {
	c, o := boiteSynchronisee(t, map[string][]string{"Inbox": {"deux"}})
	refuse := errors.New("jeton refuse")
	opt := optEcriture(t, o)
	opt.Jeton = func(context.Context) (string, error) { return "", refuse }
	if _, err := MettreALaCorbeilleDossiers(context.Background(), c, opt, []string{"Inbox"}, 1, nil); !errors.Is(err, refuse) {
		t.Errorf("jeton : %v", err)
	}
	opt = optEcriture(t, o)
	opt.Jeton = func(context.Context) (string, error) { return "mauvais", nil }
	if _, err := MettreALaCorbeilleDossiers(context.Background(), c, opt, []string{"Inbox"}, 1, nil); !errors.Is(err, imap.ErrAuthentification) {
		t.Errorf("authentification : %v", err)
	}
	if len(o.Ecritures()) != 0 {
		t.Errorf("ecritures : %v", o.Ecritures())
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 1 {
		t.Errorf("purgatoire : %+v", e)
	}
}

// avecSousCorbeille ajoute un sous-dossier a la corbeille (un dossier
// supprime dans Outlook y atterrit) et un deuxieme message a la corbeille.
func avecSousCorbeille(o *imaptest.Outlook) {
	j := time.Date(2024, 8, 1, 10, 0, 0, 0, time.UTC)
	o.Dossier("Deleted").Contenu = append(o.Dossier("Deleted").Contenu, imaptest.Message{UID: 8, Taille: 800, Date: j, De: "pub@w.example", Objet: "jete aussi"})
	o.Dossiers = append(o.Dossiers, imaptest.DossierOutlook{Nom: "Deleted/Vieux", Attributs: `\HasNoChildren`, UIDValidity: 17, Contenu: []imaptest.Message{
		{UID: 3, Taille: 300, Date: j, Lu: true, De: "ancien@v.example", Objet: "vieux"},
	}})
}

func TestViderCorbeilleDossiers(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	avecSousCorbeille(o)
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.EnvoyerPurgatoire(uidsDossier(t, c, "Deleted", "jete")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.EnvoyerPurgatoire(uidsDossier(t, c, "Inbox", "deux")); err != nil {
		t.Fatal(err)
	}
	// Arrive a la corbeille depuis la synchro : l'ecran ne l'a pas compte.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("Deleted")
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 50, Taille: 5, Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), De: "x@x.example", Objet: "tout neuf"})
	})
	o.OublierCommandes()
	var s suiviEcriture
	b, err := ViderCorbeilleDossiers(context.Background(), c, optEcriture(t, o), 3, s.rappel)
	if err != nil {
		t.Fatal(err)
	}
	if b.Deplaces != 3 || b.Taille != 700+800+300 || b.Absents+b.Ambigus+b.Refuses != 0 {
		t.Errorf("bilan : %+v", b)
	}
	if want := []string{CorbeilleVerification, CorbeilleSuppression}; !slices.Equal(s.etapes, want) || s.dernier[CorbeilleSuppression] != [2]int{3, 3} {
		t.Errorf("etapes %v, avancement %v", s.etapes, s.dernier)
	}
	want := []string{`UID STORE 7:8 +FLAGS.SILENT (\Deleted)`, `UID EXPUNGE 7:8`, `UID STORE 3 +FLAGS.SILENT (\Deleted)`, `UID EXPUNGE 3`}
	if !slices.Equal(o.Ecritures(), want) {
		t.Errorf("ecritures : %v, attendu %v", o.Ecritures(), want)
	}
	// Aucune ecriture hors de la corbeille : chaque dossier ouvert en
	// ecriture est la corbeille ou l'un de ses sous-dossiers.
	for _, cmd := range o.Commandes() {
		if strings.HasPrefix(cmd, "SELECT ") && !strings.HasPrefix(cmd, `SELECT "Deleted`) {
			t.Errorf("dossier hors corbeille ouvert en ecriture : %s", cmd)
		}
	}
	// Le message arrive entre-temps est toujours la ; le reste de la boite
	// n'a pas bouge.
	if got := uidsServeur(o, "Deleted"); !slices.Equal(got, []uint32{50}) {
		t.Errorf("corbeille : %v", got)
	}
	if got := uidsServeur(o, "Deleted/Vieux"); len(got) != 0 {
		t.Errorf("sous-dossier de la corbeille : %v", got)
	}
	if n := len(uidsServeur(o, "Inbox")) + len(uidsServeur(o, "Sent")) + len(uidsServeur(o, "Archive")) + len(uidsServeur(o, "Projets/Maison")); n != 8 {
		t.Errorf("%d messages hors corbeille, attendu 8", n)
	}
	// Cache : la corbeille est vide, le Purgatoire ne garde que le message
	// de la boite de reception.
	if got := parDossier(t, c); got["Deleted"] != 0 || got["Deleted/Vieux"] != 0 || got["Inbox"] != 4 {
		t.Errorf("carte par dossier : %v", got)
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 1 || e.TotalNombre != 8 {
		t.Errorf("purgatoire : %+v", e)
	}
	// Corbeille deja vide (dans le cache) : rien a faire.
	avant := o.Sessions()
	if b, err := ViderCorbeilleDossiers(context.Background(), c, optEcriture(t, o), 0, nil); err != nil || b.Deplaces != 0 || o.Sessions() != avant {
		t.Errorf("corbeille vide : %+v %v", b, err)
	}
}

func TestViderCorbeilleDossiersGardeFous(t *testing.T) {
	// Ecart avec le nombre affiche : rien.
	c, o := boiteSynchronisee(t, nil)
	if _, err := ViderCorbeilleDossiers(context.Background(), c, optEcriture(t, o), 2, nil); !errors.Is(err, ErrEcartCorbeille) || len(o.Ecritures()) != 0 {
		t.Errorf("ecart : %v, ecritures %v", err, o.Ecritures())
	}
	// Le serveur ne donne plus ce dossier pour la corbeille : rien.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Deleted").Attributs = `\HasNoChildren` })
	if _, err := ViderCorbeilleDossiers(context.Background(), c, optEcriture(t, o), 1, nil); !errors.Is(err, ErrCorbeilleAbsente) || len(o.Ecritures()) != 0 {
		t.Errorf("corbeille absente : %v, ecritures %v", err, o.Ecritures())
	}
	if got := uidsServeur(o, "Deleted"); len(got) != 1 {
		t.Errorf("corbeille : %v", got)
	}
	// La corbeille a change de dossier sur le serveur : l'ancien n'est pas
	// vide, meme si le cache le prend encore pour la corbeille.
	c2, o2 := boiteSynchronisee(t, nil)
	o2.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("Deleted").Attributs = `\HasNoChildren`
		o.Dossier("Deleted").Nom = "Anciens"
		o.Dossiers = append(o.Dossiers, imaptest.DossierOutlook{Nom: "Poubelle", Attributs: `\HasNoChildren \Trash`, UIDValidity: 40},
			imaptest.DossierOutlook{Nom: "Deleted", Attributs: `\HasNoChildren`, UIDValidity: 13, Contenu: []imaptest.Message{
				{UID: 7, Taille: 700, Date: time.Date(2024, 3, 7, 10, 0, 0, 0, time.UTC), De: "pub@w.example", Objet: "jete"}}})
	})
	b, err := ViderCorbeilleDossiers(context.Background(), c2, optEcriture(t, o2), 1, nil)
	if err != nil || b.Deplaces != 0 || len(o2.Ecritures()) != 0 {
		t.Errorf("dossier qui n'est plus la corbeille : %+v %v, ecritures %v", b, err, o2.Ecritures())
	}
	// Numerotation changee, message different : rien n'est supprime a tort.
	c3, o3 := boiteSynchronisee(t, nil)
	o3.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("Deleted").Contenu[0].Date = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	})
	b, err = ViderCorbeilleDossiers(context.Background(), c3, optEcriture(t, o3), 1, nil)
	if err != nil || b.Deplaces != 0 || b.Ambigus != 1 || len(o3.Ecritures()) != 0 {
		t.Errorf("message different : %+v %v, ecritures %v", b, err, o3.Ecritures())
	}
	o3.Modifier(func(o *imaptest.Outlook) { o.Dossier("Deleted").UIDValidity = 77 })
	if _, err := ViderCorbeilleDossiers(context.Background(), c3, optEcriture(t, o3), 1, nil); !errors.Is(err, ErrNumerotation) || len(o3.Ecritures()) != 0 {
		t.Errorf("numerotation : %v, ecritures %v", err, o3.Ecritures())
	}
}
