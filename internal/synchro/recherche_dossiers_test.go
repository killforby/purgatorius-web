package synchro

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

// boiteATexte : une boite synchronisee dont les messages ont un texte connu.
func boiteATexte(t *testing.T) (*imaptest.Outlook, *cache.Cache, OptionsDossiers) {
	t.Helper()
	jour := time.Date(2024, 3, 5, 9, 30, 0, 0, time.UTC)
	texte := func(s string) imaptest.CorpsOutlook {
		return imaptest.CorpsOutlook{Structure: `("text" "plain" ("charset" "utf-8") NIL NIL "8bit" 10 1 NIL NIL NIL)`, Parties: map[string]string{"1": s}}
	}
	m := func(uid uint32, objet string) imaptest.Message {
		return imaptest.Message{UID: uid, Taille: 100, Date: jour, De: "a@x.example", Objet: objet}
	}
	o := &imaptest.Outlook{
		Adresse: "texte@hotmail.example", Jeton: "ACCES",
		Dossiers: []imaptest.DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, UIDValidity: 41,
				Contenu: []imaptest.Message{m(1, "Commande"), m(2, "Bonjour"), m(5, "Compte rendu")},
				Corps: map[uint32]imaptest.CorpsOutlook{
					1: texte("Votre facture est jointe.\r\n"), 2: texte("Rien a signaler.\r\n"),
					5: texte("Réunion du 3 : la facture du traiteur est payée.\r\n"),
				}},
			{Nom: "Sent", Attributs: `\HasNoChildren \Sent`, UIDValidity: 42,
				Contenu: []imaptest.Message{m(1, "Re: Commande")},
				Corps:   map[uint32]imaptest.CorpsOutlook{1: texte("Merci pour la facture.\r\n")}},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, UIDValidity: 43,
				Contenu: []imaptest.Message{m(9, "Pub")},
				Corps:   map[uint32]imaptest.CorpsOutlook{9: texte("Aucune facture ici ? Si, une.\r\n")}},
			{Nom: "Vide", Attributs: `\HasNoChildren`, UIDValidity: 44},
		},
	}
	c := cacheTest(t)
	opt := OptionsDossiers{
		Adresse: o.Adresse, Jeton: func(context.Context) (string, error) { return "ACCES", nil },
		Connecter: func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil },
	}
	if _, err := LancerDossiers(context.Background(), c, opt, nil); err != nil {
		t.Fatal(err)
	}
	o.OublierCommandes()
	return o, c, opt
}

// objetsDe : objets des messages trouves, tries.
func objetsDe(t *testing.T, c *cache.Cache, uids []uint32) string {
	t.Helper()
	lignes, err := c.Lignes(uids)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range lignes {
		out = append(out, l.Objet)
	}
	return strings.Join(out, " | ")
}

// Recherche dans le texte : chaque dossier qui a des messages est ouvert en
// lecture seule et fouille ; les UID rendus sont ceux du cache.
func TestRechercheTexteDossiers(t *testing.T) {
	o, c, opt := boiteATexte(t)
	var etapes []string
	b, err := RechercherTexteDossiers(context.Background(), c, opt, "  Facture  facture ", func(d string, faits, total int) {
		etapes = append(etapes, d+" "+string(rune('0'+faits))+"/"+string(rune('0'+total)))
	})
	if err != nil {
		t.Fatal(err)
	}
	trouves := objetsDe(t, c, b.UIDs)
	for _, objet := range []string{"Commande", "Compte rendu", "Re: Commande", "Pub"} {
		if !strings.Contains(trouves, objet) {
			t.Fatalf("%q absent des messages trouves : %q", objet, trouves)
		}
	}
	if strings.Contains(trouves, "Bonjour") {
		t.Fatalf("message sans le mot parmi les trouves : %q", trouves)
	}
	if len(b.UIDs) != 4 || b.Dossiers != 3 || b.Ignores != 0 || b.SansAccents || strings.Join(b.Mots, " ") != "Facture" {
		t.Fatalf("bilan : %+v", b)
	}
	if got := strings.Join(etapes, ", "); got != "Deleted 0/3, Inbox 1/3, Sent 2/3,  3/3" {
		t.Fatalf("avancement : %q", got)
	}
	cmds := strings.Join(o.Commandes(), "|")
	for _, attendu := range []string{`EXAMINE "Deleted"|UID SEARCH BODY "Facture"`, `EXAMINE "Inbox"|UID SEARCH BODY "Facture"`, `EXAMINE "Sent"|UID SEARCH BODY "Facture"`} {
		if !strings.Contains(cmds, attendu) {
			t.Fatalf("commande absente %q dans %q", attendu, cmds)
		}
	}
	if strings.Contains(cmds, `"Vide"`) || strings.Contains(cmds, "FETCH") || o.Sessions() != 2 {
		t.Fatalf("dossier vide fouille, message lu, ou plusieurs sessions (%d) : %q", o.Sessions(), cmds)
	}
	o.VerifierLectureSeule(t)

	// Plusieurs mots : tous exiges. Aucun resultat : liste vide, pas nil.
	if b, err = RechercherTexteDossiers(context.Background(), c, opt, "facture traiteur", nil); err != nil || objetsDe(t, c, b.UIDs) != "Compte rendu" {
		t.Fatalf("deux mots : %+v %v", b, err)
	}
	if b, err = RechercherTexteDossiers(context.Background(), c, opt, "introuvable", nil); err != nil || b.UIDs == nil || len(b.UIDs) != 0 || b.Dossiers != 3 {
		t.Fatalf("aucun resultat : %+v %v", b, err)
	}
	if _, err = RechercherTexteDossiers(context.Background(), c, opt, "  \t ", nil); !errors.Is(err, ErrRechercheVide) {
		t.Fatalf("recherche vide : %v", err)
	}
}

// Mot accentue : Exchange refuse l'UTF-8, la recherche repart sans accents
// (une seule fois) et le signale.
func TestRechercheTexteSansAccents(t *testing.T) {
	o, c, opt := boiteATexte(t)
	o.Modifier(func(o *imaptest.Outlook) { o.RechercheSansAccents = true })
	b, err := RechercherTexteDossiers(context.Background(), c, opt, "Réunion payée", nil)
	if err != nil {
		t.Fatal(err)
	}
	if objetsDe(t, c, b.UIDs) != "Compte rendu" || !b.SansAccents || strings.Join(b.Mots, " ") != "reunion payee" || b.Dossiers != 3 {
		t.Fatalf("bilan : %+v", b)
	}
	refus := 0
	for _, cmd := range o.Commandes() {
		if strings.HasPrefix(cmd, "UID SEARCH CHARSET") {
			refus++
		}
	}
	if refus != 1 {
		t.Fatalf("%d essais en UTF-8, attendu 1 : %q", refus, o.Commandes())
	}
	o.VerifierLectureSeule(t)

	// Serveur qui accepte l'UTF-8 : les mots partent tels quels.
	o.Modifier(func(o *imaptest.Outlook) { o.RechercheUTF8, o.RechercheSansAccents = true, false })
	if b, err = RechercherTexteDossiers(context.Background(), c, opt, "Réunion", nil); err != nil || b.SansAccents || objetsDe(t, c, b.UIDs) != "Compte rendu" || b.Mots[0] != "Réunion" {
		t.Fatalf("UTF-8 accepte : %+v %v", b, err)
	}
	// Mot qui n'est pas en ASCII meme sans accents, serveur ASCII seulement.
	o.Modifier(func(o *imaptest.Outlook) { o.RechercheUTF8 = false })
	if b, err = RechercherTexteDossiers(context.Background(), c, opt, "привет", nil); !errors.Is(err, ErrRechercheImpossible) || len(b.UIDs) != 0 {
		t.Fatalf("mot impossible : %+v %v", b, err)
	}
}

// Dossiers sautes : renumerote depuis la synchro, disparu, ou que le serveur
// refuse de fouiller. Les autres sont fouilles.
func TestRechercheTexteDossiersSautes(t *testing.T) {
	o, c, opt := boiteATexte(t)
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("Sent").UIDValidity = 99
		o.Dossier("Deleted").RefusRecherche = true
	})
	b, err := RechercherTexteDossiers(context.Background(), c, opt, "facture", nil)
	if err != nil || objetsDe(t, c, b.UIDs) != "Commande | Compte rendu" || b.Dossiers != 1 || b.Ignores != 2 {
		t.Fatalf("bilan : %+v %v", b, err)
	}
	for _, cmd := range o.Commandes() {
		if strings.HasPrefix(cmd, "UID SEARCH") && cmd != `UID SEARCH BODY "facture"` {
			t.Fatalf("commande inattendue : %q", cmd)
		}
	}
	// Un message arrive depuis la synchro n'est pas dans le cache : ignore.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier("Inbox")
		d.Contenu = append(d.Contenu, imaptest.Message{UID: 77, Taille: 10, Date: time.Now(), De: "n@x.example", Objet: "Nouvelle facture"})
	})
	if b, err = RechercherTexteDossiers(context.Background(), c, opt, "facture", nil); err != nil || len(b.UIDs) != 2 {
		t.Fatalf("message hors cache : %+v %v", b, err)
	}
	// Dossier disparu du serveur.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossiers = o.Dossiers[:1] })
	if b, err = RechercherTexteDossiers(context.Background(), c, opt, "facture", nil); err != nil || len(b.UIDs) != 2 || b.Dossiers != 1 || b.Ignores != 2 {
		t.Fatalf("dossiers disparus : %+v %v", b, err)
	}
}

// Echecs : debit limite par le serveur, jeton refuse, arret demande. Rien
// n'est rendu a moitie.
func TestRechercheTexteEchecs(t *testing.T) {
	o, c, opt := boiteATexte(t)
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 100 })
	b, err := RechercherTexteDossiers(context.Background(), c, opt, "facture", nil)
	if !LimiteDeDebit(err) || len(b.UIDs) != 0 {
		t.Fatalf("debit limite : %+v %v", b, err)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 0 })

	mauvais := opt
	mauvais.Jeton = func(context.Context) (string, error) { return "PERIME", nil }
	if _, err = RechercherTexteDossiers(context.Background(), c, mauvais, "facture", nil); !errors.Is(err, imap.ErrAuthentification) {
		t.Fatalf("jeton refuse : %v", err)
	}
	sans := opt
	sans.Jeton = func(context.Context) (string, error) { return "", errors.New("pas de jeton") }
	avant := o.Sessions()
	if _, err = RechercherTexteDossiers(context.Background(), c, sans, "facture", nil); err == nil || o.Sessions() != avant {
		t.Fatalf("sans jeton : %v, %d sessions ouvertes", err, o.Sessions()-avant)
	}

	// Arret pendant la recherche : au deuxieme dossier.
	ctx, annuler := context.WithCancel(context.Background())
	b, err = RechercherTexteDossiers(ctx, c, opt, "facture", func(_ string, faits, _ int) {
		if faits == 1 {
			annuler()
		}
	})
	if !errors.Is(err, context.Canceled) || len(b.UIDs) != 0 {
		t.Fatalf("arret : %+v %v", b, err)
	}
}
