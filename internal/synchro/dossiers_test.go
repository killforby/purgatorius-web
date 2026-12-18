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

const jetonTest = "jeton-d-acces"

// outlookTest : une boite Outlook de neuf messages dans cinq dossiers, plus
// un dossier vide et un dossier non selectionnable.
func outlookTest() *imaptest.Outlook {
	j := func(annee, jour int) time.Time { return time.Date(annee, 3, jour, 10, 0, 0, 0, time.UTC) }
	return &imaptest.Outlook{
		Adresse: "moi@outlook.example", Jeton: jetonTest,
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Archive", Attributs: `\HasNoChildren`, UIDValidity: 14, Contenu: []imaptest.Message{
				{UID: 1, Taille: 900, Date: j(2019, 4), Lu: true, De: "notaire@etude.example", Objet: "acte"},
			}},
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 11, Contenu: []imaptest.Message{
				{UID: 1, Taille: 1000, Date: j(2021, 1), Lu: true, De: "Alice <alice@x.example>", A: "moi@outlook.example", Objet: "un"},
				{UID: 2, Taille: 2000, Date: j(2022, 2), De: "promo@y.example", Objet: "deux"},
				{UID: 3, Taille: 30000, Date: j(2023, 3), De: "bob@x.example", Objet: "trois", PJ: 25000},
				{UID: 5, Taille: 5000, Date: j(2024, 5), Lu: true, De: "carl@z.example", Objet: "cinq"},
				{UID: 9, Taille: 9000, Date: j(2024, 9), De: "promo@y.example", Objet: "neuf"},
			}},
			{Nom: "Junk", Attributs: `\HasNoChildren \Junk`, UIDValidity: 15},
			{Nom: "Sent", Attributs: `\HasNoChildren \Sent`, UIDValidity: 12, Contenu: []imaptest.Message{
				{UID: 4, Taille: 400, Date: j(2024, 6), Lu: true, De: "moi@outlook.example", A: "alice@x.example", Objet: "reponse"},
			}},
			{Nom: "Deleted", Attributs: `\Marked \HasChildren \Trash`, UIDValidity: 13, Contenu: []imaptest.Message{
				{UID: 7, Taille: 700, Date: j(2024, 7), De: "pub@w.example", Objet: "jete"},
			}},
			{Nom: "Projets", Attributs: `\Noselect \HasChildren`},
			{Nom: "Projets/Maison", Attributs: `\HasNoChildren`, UIDValidity: 16, Contenu: []imaptest.Message{
				{UID: 2, Taille: 6000, Date: j(2020, 8), Lu: true, De: "artisan@v.example", Objet: "devis"},
			}},
		},
	}
}

// journalDossiers : etapes et jetons d'une synchro de test.
type journalDossiers struct {
	etapes []string
	jetons int
	pauses []time.Duration
}

// lancerDossiers : une synchro contre la fausse boite Outlook (lots de 2),
// puis verification que rien n'a pu modifier la boite. Les attentes sont
// notees, pas attendues.
func lancerDossiers(t *testing.T, c *cache.Cache, o *imaptest.Outlook, opt OptionsDossiers) (Bilan, *journalDossiers, error) {
	t.Helper()
	jr := &journalDossiers{}
	ancienne := pause
	pause = func(ctx context.Context, d time.Duration) error { jr.pauses = append(jr.pauses, d); return ctx.Err() }
	defer func() { pause = ancienne }()
	opt.Adresse = "moi@outlook.example"
	if opt.Lot == 0 {
		opt.Lot = 2
	}
	if opt.Jeton == nil {
		opt.Jeton = func(context.Context) (string, error) { jr.jetons++; return jetonTest, nil }
	}
	opt.Connecter = func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil }
	bilan, err := LancerDossiers(context.Background(), c, opt, func(p Progression) {
		if n := len(jr.etapes); n == 0 || jr.etapes[n-1] != p.Etape {
			jr.etapes = append(jr.etapes, p.Etape)
		}
	})
	o.VerifierLectureSeule(t)
	return bilan, jr, err
}

// parDossier : nombre de messages de la carte par dossier.
func parDossier(t *testing.T, c *cache.Cache) map[string]int {
	t.Helper()
	n, err := c.Carte(cache.RequeteCarte{Axes: []string{"dossier"}, Metrique: "nombre"})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, x := range n.Noeuds {
		out[x.Cle] = x.Nombre
	}
	return out
}

// lignesDossier : lignes de la liste d'un dossier, par objet.
func lignesDossier(t *testing.T, c *cache.Cache, dossier string) map[string]cache.LigneMessage {
	t.Helper()
	idx, err := c.IndexListe(cache.RequeteListe{Chemin: []cache.Filtre{{Axe: "dossier", Valeur: dossier}}, Tri: "date"})
	if err != nil {
		t.Fatal(err)
	}
	lignes, err := c.Lignes(idx.UIDs)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]cache.LigneMessage{}
	for _, l := range lignes {
		out[l.Objet] = l
	}
	return out
}

// fetchsMessages : FETCH de messages (pas de drapeaux seuls) recus.
func fetchsMessages(o *imaptest.Outlook) []string {
	var out []string
	for _, c := range o.Commandes() {
		if strings.HasPrefix(c, "UID FETCH") && strings.Contains(c, "RFC822.SIZE") {
			out = append(out, c)
		}
	}
	return out
}

func TestDossiersPremiereSynchro(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	b, jr, err := lancerDossiers(t, c, o, OptionsDossiers{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 9 || b.Total != 9 || b.Supprimes != 0 || b.Actualises != 0 {
		t.Errorf("bilan : %+v", b)
	}
	if want := []string{EtapeConnexion, EtapeListe, EtapeEntetes, EtapeTerminee}; !slices.Equal(jr.etapes, want) {
		t.Errorf("etapes : %v, attendu %v", jr.etapes, want)
	}
	// Tous les dossiers sont dans la carte, corbeille comprise ; le dossier
	// vide et le dossier non selectionnable n'y ajoutent rien.
	want := map[string]int{"Inbox": 5, "Sent": 1, "Deleted": 1, "Archive": 1, "Projets/Maison": 1}
	if got := parDossier(t, c); len(got) != len(want) {
		t.Errorf("carte par dossier : %v", got)
	} else {
		for k, v := range want {
			if got[k] != v {
				t.Errorf("dossier %s : %d messages, attendu %d", k, got[k], v)
			}
		}
	}
	// La boite de reception est lue en premier, la corbeille en dernier, et
	// le dossier non selectionnable n'est jamais ouvert.
	var ouverts []string
	for _, cmd := range o.Commandes() {
		if strings.HasPrefix(cmd, "EXAMINE ") {
			ouverts = append(ouverts, cmd)
		}
	}
	if len(ouverts) == 0 || ouverts[0] != `EXAMINE "Inbox"` || ouverts[len(ouverts)-1] != `EXAMINE "Deleted"` {
		t.Errorf("ordre des dossiers : %v", ouverts)
	}
	if slices.Contains(ouverts, `EXAMINE "Projets"`) {
		t.Error("dossier non selectionnable ouvert")
	}
	// Contenu des lignes : expediteur, destinataire, lu, piece jointe, boite.
	boite := lignesDossier(t, c, "Inbox")
	if l := boite["un"]; l.Expediteur != "alice@x.example" || l.Nom != "Alice" || !l.Lu || l.Taille != 1000 || l.Destinataire != "moi@outlook.example" || l.Boite != "recu" {
		t.Errorf("message un : %+v", l)
	}
	if l := boite["trois"]; l.PJ != 25000 || l.Lu {
		t.Errorf("message trois : %+v", l)
	}
	if l := lignesDossier(t, c, "Sent")["reponse"]; l.Boite != "envoye" || l.Destinataire != "alice@x.example" {
		t.Errorf("message envoye : %+v", l)
	}
	if l := lignesDossier(t, c, "Projets/Maison")["devis"]; !slices.Equal(l.Libelles, []string{"Projets/Maison"}) || time.Unix(l.Date, 0).UTC().Year() != 2020 {
		t.Errorf("message devis : %+v", l)
	}
	if v, _ := c.Meta("uidvalidity"); v != marqueDossiers {
		t.Errorf("marque de synchro : %q", v)
	}
	if v, _ := c.Meta("derniere_synchro"); v == "" {
		t.Error("date de derniere synchro absente")
	}
}

func TestDossiersRepriseSansChangement(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	avant := len(fetchsMessages(o))
	b, _, err := lancerDossiers(t, c, o, OptionsDossiers{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 0 || b.Supprimes != 0 || b.Actualises != 0 || b.Total != 9 {
		t.Errorf("bilan : %+v", b)
	}
	if n := len(fetchsMessages(o)) - avant; n != 0 {
		t.Errorf("%d messages relus alors que rien n'a change", n)
	}
}

func TestDossiersChangements(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.EnvoyerPurgatoire(uidsDossier(t, c, "Inbox", "deux", "neuf")); err != nil {
		t.Fatal(err)
	}
	o.Modifier(func(o *imaptest.Outlook) {
		boite := o.Dossier("Inbox")
		// « un » supprime, « deux » lu ailleurs, « cinq » range dans Archive
		// (nouvel UID), un nouveau message recu.
		boite.Contenu = slices.DeleteFunc(boite.Contenu, func(m imaptest.Message) bool { return m.UID == 1 || m.UID == 5 })
		for i := range boite.Contenu {
			if boite.Contenu[i].UID == 2 {
				boite.Contenu[i].Lu = true
			}
		}
		boite.Contenu = append(boite.Contenu, imaptest.Message{UID: 12, Taille: 1200, Date: time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC), De: "dora@x.example", Objet: "douze"})
		archive := o.Dossier("Archive")
		archive.Contenu = append(archive.Contenu, imaptest.Message{UID: 2, Taille: 5000, Date: time.Date(2024, 3, 5, 10, 0, 0, 0, time.UTC), Lu: true, De: "carl@z.example", Objet: "cinq"})
		// Dossier supprime, corbeille videe.
		o.Dossiers = slices.DeleteFunc(o.Dossiers, func(d imaptest.DossierOutlook) bool { return d.Nom == "Projets/Maison" })
		o.Dossier("Deleted").Contenu = nil
	})
	avant := len(fetchsMessages(o))
	b, _, err := lancerDossiers(t, c, o, OptionsDossiers{})
	if err != nil {
		t.Fatal(err)
	}
	// Lus : douze et cinq (dans Archive). Supprimes : un, cinq (Inbox), jete,
	// devis. Actualises : deux.
	if b.Lus != 2 || b.Supprimes != 4 || b.Actualises != 1 || b.Total != 7 {
		t.Errorf("bilan : %+v", b)
	}
	if n := len(fetchsMessages(o)) - avant; n != 2 {
		t.Errorf("%d FETCH de messages, attendu 2 (un par dossier change)", n)
	}
	got := parDossier(t, c)
	// « neuf » et « deux » sont au Purgatoire, donc hors de la carte.
	if got["Inbox"] != 2 || got["Archive"] != 2 || got["Sent"] != 1 || got["Deleted"] != 0 || got["Projets/Maison"] != 0 {
		t.Errorf("carte par dossier : %v", got)
	}
	e, err := c.EtatDuPurgatoire()
	if err != nil {
		t.Fatal(err)
	}
	if e.Nombre != 2 || e.TotalNombre != 7 || e.NonLus != 1 {
		t.Errorf("purgatoire : %+v", e)
	}
	ds, err := c.Dossiers()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.Nom == "Projets/Maison" {
			t.Error("dossier supprime encore dans le cache")
		}
	}
}

// uidsDossier : numeros locaux des messages d'un dossier, par objet.
func uidsDossier(t *testing.T, c *cache.Cache, dossier string, objets ...string) []uint32 {
	t.Helper()
	lignes := lignesDossier(t, c, dossier)
	var out []uint32
	for _, o := range objets {
		l, ok := lignes[o]
		if !ok {
			t.Fatalf("message %q absent du dossier %s", o, dossier)
		}
		out = append(out, l.UID)
	}
	return out
}

func TestDossiersUIDValidityChangee(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	// La boite de reception est renumerotee : memes messages, nouveaux UID.
	o.Modifier(func(o *imaptest.Outlook) {
		boite := o.Dossier("Inbox")
		boite.UIDValidity = 99
		for i := range boite.Contenu {
			boite.Contenu[i].UID += 100
		}
	})
	avant := len(fetchsMessages(o))
	b, _, err := lancerDossiers(t, c, o, OptionsDossiers{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 5 || b.Total != 9 {
		t.Errorf("bilan : %+v", b)
	}
	// Seule la boite de reception est relue (5 messages par lots de 2).
	if n := len(fetchsMessages(o)) - avant; n != 3 {
		t.Errorf("%d FETCH de messages, attendu 3", n)
	}
	if got := parDossier(t, c); got["Inbox"] != 5 || got["Sent"] != 1 || got["Archive"] != 1 {
		t.Errorf("carte par dossier : %v", got)
	}
	if r, _ := c.Resumer(); r.Messages != 9 {
		t.Errorf("%d messages en cache, attendu 9", r.Messages)
	}
}

func TestDossiersConnexionCoupee(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	o.CoupureFetch = 2 // la connexion tombe au deuxieme lot
	b, jr, err := lancerDossiers(t, c, o, OptionsDossiers{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 9 || b.Total != 9 {
		t.Errorf("bilan : %+v", b)
	}
	if o.Sessions() != 2 || jr.jetons != 2 {
		t.Errorf("%d sessions, %d jetons demandes, attendu 2 et 2", o.Sessions(), jr.jetons)
	}
	if len(jr.pauses) != 1 {
		t.Errorf("attentes avant reprise : %v", jr.pauses)
	}
	if r, _ := c.Resumer(); r.Messages != 9 {
		t.Errorf("%d messages en cache, attendu 9", r.Messages)
	}
	// Le premier lot, deja en cache, n'est pas relu a la reprise.
	vus := map[string]int{}
	for _, f := range fetchsMessages(o) {
		vus[f]++
	}
	if n := vus["UID FETCH 5,9 (UID RFC822.SIZE INTERNALDATE FLAGS BODYSTRUCTURE BODY.PEEK[HEADER.FIELDS (FROM SUBJECT TO CC)])"]; n != 1 {
		t.Errorf("premier lot lu %d fois", n)
	}
}

func TestDossiersSessionPerdue(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	// Au troisieme lot, le serveur refuse tout sans couper (jeton expire).
	o.PerteSession = 3
	b, jr, err := lancerDossiers(t, c, o, OptionsDossiers{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 9 || o.Sessions() != 2 || jr.jetons != 2 {
		t.Errorf("bilan %+v, %d sessions, %d jetons", b, o.Sessions(), jr.jetons)
	}
	if r, _ := c.Resumer(); r.Messages != 9 {
		t.Errorf("%d messages en cache, attendu 9", r.Messages)
	}
}

// Le serveur coupe a chaque lecture de messages : la synchro isole le lot,
// ecarte deux messages lus seuls, puis renonce (ce n'est pas l'affaire de
// quelques messages). Rien n'est mis en cache.
func TestDossiersAbandonSansProgres(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	o.CoupureToujours = true
	_, jr, err := lancerDossiers(t, c, o, OptionsDossiers{})
	if err == nil {
		t.Fatal("synchro reussie alors que le serveur coupe a chaque lecture")
	}
	// Lot 9,5 deux fois ; 9 seul ; 5 seul deux fois ; lot 3,2 deux fois ; 3 seul.
	if o.Sessions() != 8 || len(jr.pauses) != 7 {
		t.Errorf("%d sessions, attentes %v ; attendu 8 sessions et 7 attentes", o.Sessions(), jr.pauses)
	}
	if r, _ := c.Resumer(); r.Messages != 0 {
		t.Errorf("%d messages en cache", r.Messages)
	}
}

// La connexion tombe ailleurs que pendant la lecture d'un lot (ici pendant
// l'inventaire) : trois essais, puis l'erreur, sans rien ecarter.
func TestDossiersAbandonHorsLecture(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	o.CoupureInventaire = true
	_, jr, err := lancerDossiers(t, c, o, OptionsDossiers{})
	if err == nil {
		t.Fatal("synchro reussie alors que le serveur coupe a chaque inventaire")
	}
	if o.Sessions() != 3 || len(jr.pauses) != 2 {
		t.Errorf("%d sessions, attentes %v ; attendu 3 sessions et 2 attentes", o.Sessions(), jr.pauses)
	}
	if n := len(fetchsMessages(o)); n != 0 {
		t.Errorf("%d lectures de messages", n)
	}
}

// Un message fait tomber la connexion a chaque lecture : le lot est relu
// message par message, le fautif est ecarte, tout le reste est lu.
func TestDossiersMessageFatal(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	o.Dossier("Inbox").Fatals = map[uint32]bool{3: true}
	b, jr, err := lancerDossiers(t, c, o, OptionsDossiers{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 8 || b.Total != 9 {
		t.Errorf("bilan : %+v", b)
	}
	// Lots 9,5 puis 3,2 (coupure) ; 3,2 de nouveau ; 3 seul ; reprise sans 3.
	if o.Sessions() != 4 || len(jr.pauses) != 3 {
		t.Errorf("%d sessions, attentes %v ; attendu 4 sessions et 3 attentes", o.Sessions(), jr.pauses)
	}
	lignes := lignesDossier(t, c, "Inbox")
	if _, ok := lignes["trois"]; ok || len(lignes) != 4 {
		t.Errorf("boite de reception : %d messages, le fautif present : %v", len(lignes), ok)
	}
	if got := parDossier(t, c); got["Sent"] != 1 || got["Deleted"] != 1 || got["Archive"] != 1 || got["Projets/Maison"] != 1 {
		t.Errorf("dossiers suivants non lus : %v", got)
	}
	// Le message n'est lu qu'une fois dans un lot apres la premiere coupure :
	// ses voisins ne sont pas relus en boucle.
	n := 0
	for _, f := range fetchsMessages(o) {
		if strings.HasPrefix(f, "UID FETCH 2:3 ") {
			n++
		}
	}
	if n != 2 {
		t.Errorf("lot fautif lu %d fois, attendu 2", n)
	}
	// Synchro suivante : le message est retente, seul, puis ecarte de nouveau.
	avant := o.Sessions()
	b, _, err = lancerDossiers(t, c, o, OptionsDossiers{})
	if err != nil || b.Lus != 0 {
		t.Fatalf("reprise : %+v %v", b, err)
	}
	if n := o.Sessions() - avant; n != 3 {
		t.Errorf("%d sessions a la reprise, attendu 3", n)
	}
	// Redevenu lisible, il entre dans la carte.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").Fatals = nil })
	if b, _, err = lancerDossiers(t, c, o, OptionsDossiers{}); err != nil || b.Lus != 1 {
		t.Errorf("bilan %+v, erreur %v", b, err)
	}
}

// Reponse abimee du serveur pour un message : meme traitement qu'une
// coupure (la session n'est plus fiable), sans blocage.
func TestDossiersReponseMalformee(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	o.Dossier("Sent").Malformes = map[uint32]bool{4: true}
	fini := make(chan struct{})
	var b Bilan
	var err error
	go func() {
		defer close(fini)
		b, _, err = lancerDossiers(t, c, o, OptionsDossiers{})
	}()
	select {
	case <-fini:
	case <-time.After(10 * time.Second):
		t.Fatal("la synchro reste bloquee sur une reponse abimee")
	}
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 8 || b.Total != 9 {
		t.Errorf("bilan : %+v", b)
	}
	if got := parDossier(t, c); got["Sent"] != 0 || got["Inbox"] != 5 || got["Deleted"] != 1 {
		t.Errorf("carte par dossier : %v", got)
	}
}

// Un message ecarte pour coupure laisse le Purgatoire intact, comme un
// message refuse.
func TestDossiersFatalGardePurgatoire(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.EnvoyerPurgatoire(uidsDossier(t, c, "Inbox", "trois")); err != nil {
		t.Fatal(err)
	}
	if err := c.Vider(); err != nil {
		t.Fatal(err)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").Fatals = map[uint32]bool{3: true} })
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").Fatals = nil })
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 1 || e.TotalNombre != 9 {
		t.Errorf("purgatoire : %+v", e)
	}
}

func TestLots(t *testing.T) {
	suspects := map[uint32]bool{7: true, 6: true, 2: true}
	got := lots([]uint32{9, 8, 7, 6, 5, 4, 3, 2, 1}, 3, suspects)
	want := [][]uint32{{9, 8}, {7}, {6}, {5, 4, 3}, {2}, {1}}
	if len(got) != len(want) {
		t.Fatalf("lots : %v", got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("lot %d : %v, attendu %v", i, got[i], want[i])
		}
	}
	if got := lots(nil, 3, nil); len(got) != 0 {
		t.Errorf("lots d'une liste vide : %v", got)
	}
}

func TestDossiersMessagesIllisibles(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	boite := o.Dossier("Inbox")
	boite.SansStructure = map[uint32]bool{3: true} // lisible sans sa structure
	boite.Illisibles = map[uint32]bool{5: true}    // jamais lisible
	if _, err := c.EnvoyerPurgatoire(nil); err != nil {
		t.Fatal(err)
	}
	b, _, err := lancerDossiers(t, c, o, OptionsDossiers{Lot: 5})
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 8 || b.Total != 9 {
		t.Errorf("bilan : %+v", b)
	}
	lignes := lignesDossier(t, c, "Inbox")
	if len(lignes) != 4 {
		t.Errorf("%d messages dans la boite de reception, attendu 4", len(lignes))
	}
	if _, ok := lignes["cinq"]; ok {
		t.Error("message illisible present dans le cache")
	}
	// Lu sans sa structure : present, piece jointe inconnue.
	if l, ok := lignes["trois"]; !ok || l.PJ != 0 || l.Taille != 30000 {
		t.Errorf("message trois : %+v (present : %v)", l, ok)
	}
	// La synchro suivante retente le message ecarte, et lui seul.
	avant := len(fetchsMessages(o))
	b, _, err = lancerDossiers(t, c, o, OptionsDossiers{Lot: 5})
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 0 {
		t.Errorf("bilan de la reprise : %+v", b)
	}
	for _, f := range fetchsMessages(o)[avant:] {
		if !strings.HasPrefix(f, "UID FETCH 5 ") {
			t.Errorf("lecture inattendue a la reprise : %s", f)
		}
	}
	// Redevenu lisible, il entre dans la carte.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").Illisibles = nil })
	if b, _, err = lancerDossiers(t, c, o, OptionsDossiers{Lot: 5}); err != nil || b.Lus != 1 {
		t.Errorf("bilan %+v, erreur %v", b, err)
	}
}

// Un message illisible laisse le Purgatoire intact : apres une recreation du
// cache, une entree dont le message n'a pas pu etre relu ne doit pas etre
// prise pour un message disparu.
func TestDossiersPurgatoireGardeSiIncomplet(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.EnvoyerPurgatoire(uidsDossier(t, c, "Inbox", "cinq", "neuf")); err != nil {
		t.Fatal(err)
	}
	// Le cache est vide (comme apres sa recreation), le Purgatoire reste.
	if err := c.Vider(); err != nil {
		t.Fatal(err)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").Illisibles = map[uint32]bool{5: true} })
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 1 {
		t.Errorf("purgatoire apres relecture partielle : %+v", e)
	}
	// Le message redevient lisible : il retrouve sa place au Purgatoire.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("Inbox").Illisibles = nil })
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	if e, _ := c.EtatDuPurgatoire(); e.Nombre != 2 || e.TotalNombre != 9 {
		t.Errorf("purgatoire apres relecture complete : %+v", e)
	}
}

func TestDossiersToutRefuse(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	boite := o.Dossier("Inbox")
	boite.Illisibles = map[uint32]bool{}
	for u := uint32(20); u < 30; u++ {
		boite.Contenu = append(boite.Contenu, imaptest.Message{UID: u, Taille: 100, Date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), De: "x@x.example", Objet: "x"})
	}
	for _, m := range boite.Contenu {
		boite.Illisibles[m.UID] = true
	}
	_, _, err := lancerDossiers(t, c, o, OptionsDossiers{Lot: 10})
	var es *imap.ErreurServeur
	if !errors.As(err, &es) {
		t.Fatalf("erreur : %v, attendu le refus du serveur", err)
	}
	if o.Sessions() != 3 {
		t.Errorf("%d sessions, attendu 3", o.Sessions())
	}
	if r, _ := c.Resumer(); r.Messages != 0 {
		t.Errorf("%d messages en cache", r.Messages)
	}
}

func TestDossiersLimiteDeDebit(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	o.Limites = 2
	b, jr, err := lancerDossiers(t, c, o, OptionsDossiers{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Lus != 9 || o.Sessions() != 1 {
		t.Errorf("bilan %+v, %d sessions", b, o.Sessions())
	}
	// Le serveur demande 1,5 s : on attend ce temps plus une seconde.
	if want := []time.Duration{2500 * time.Millisecond, 2500 * time.Millisecond}; !slices.Equal(jr.pauses, want) {
		t.Errorf("attentes : %v, attendu %v", jr.pauses, want)
	}

	// Limitation qui dure : la synchro s'arrete, sans ecarter de message.
	c2, o2 := cacheTest(t), outlookTest()
	o2.Limites = 1000
	_, jr, err = lancerDossiers(t, c2, o2, OptionsDossiers{})
	if !LimiteDeDebit(err) {
		t.Fatalf("erreur : %v, attendu une limitation de debit", err)
	}
	if len(jr.pauses) != attentesMax || o2.Sessions() != 1 {
		t.Errorf("attentes %v, %d sessions", jr.pauses, o2.Sessions())
	}
	if r, _ := c2.Resumer(); r.Messages != 0 {
		t.Errorf("%d messages en cache", r.Messages)
	}
}

func TestDossiersJeton(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	// Jeton impossible a obtenir : pas de connexion.
	refuse := errors.New("jeton refuse")
	_, _, err := lancerDossiers(t, c, o, OptionsDossiers{Jeton: func(context.Context) (string, error) { return "", refuse }})
	if !errors.Is(err, refuse) || o.Sessions() != 0 {
		t.Errorf("erreur %v, %d sessions", err, o.Sessions())
	}
	// Jeton refuse par le serveur : erreur d'authentification, sans reprise.
	_, _, err = lancerDossiers(t, c, o, OptionsDossiers{Jeton: func(context.Context) (string, error) { return "mauvais", nil }})
	if !errors.Is(err, imap.ErrAuthentification) || o.Sessions() != 1 {
		t.Errorf("erreur %v, %d sessions", err, o.Sessions())
	}
	if err != nil && strings.Contains(err.Error(), "mauvais") {
		t.Error("le jeton apparait dans l'erreur")
	}
}

func TestDossiersListeVide(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	// Le serveur ne liste plus rien : le cache n'est pas vide pour autant.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossiers = nil })
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); !errors.Is(err, ErrAucunDossier) {
		t.Errorf("erreur : %v", err)
	}
	if r, _ := c.Resumer(); r.Messages != 9 {
		t.Errorf("%d messages en cache, attendu 9", r.Messages)
	}
}

func TestDossiersAnnulation(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	var cli *imap.Client
	opt := OptionsDossiers{
		Adresse: "moi@outlook.example", Lot: 2,
		Jeton:     func(context.Context) (string, error) { return jetonTest, nil },
		Connecter: func(context.Context) (*imap.Client, error) { cli = o.Connecter(t); return cli, nil },
	}
	// Annulation apres le premier lot : la connexion est fermee, comme le
	// fait imap.Connecter quand son contexte est annule.
	_, err := LancerDossiers(ctx, c, opt, func(p Progression) {
		if p.Etape == EtapeEntetes && p.Faits > 0 {
			annuler()
			cli.Fermer()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("erreur : %v", err)
	}
	if o.Sessions() != 1 {
		t.Errorf("%d sessions : la synchro annulee s'est reconnectee", o.Sessions())
	}
	if r, _ := c.Resumer(); r.Messages != 2 {
		t.Errorf("%d messages en cache, attendu 2 (le premier lot)", r.Messages)
	}
}
