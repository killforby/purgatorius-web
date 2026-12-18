package synchro

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

// Lecture des en-tetes de desinscription de messages choisis dans plusieurs
// dossiers : lecture seule, une session ; ce qui n'est plus a sa place est
// absent du resultat.
func TestLireEntetesListe(t *testing.T) {
	c, o := cacheTest(t), outlookTest()
	marquer := func(dossier string, uid uint32, valeur string, unClic bool) {
		d := o.Dossier(dossier)
		for i := range d.Contenu {
			if d.Contenu[i].UID == uid {
				d.Contenu[i].Desabonnement, d.Contenu[i].UnClic = valeur, unClic
			}
		}
	}
	marquer("Inbox", 2, "<https://y.example/u?id=2>", true)
	marquer("Inbox", 9, "<mailto:stop@y.example>", false)
	marquer("Archive", 1, "<https://etude.example/u>", false)
	marquer("Deleted", 7, "<https://w.example/u>", true)
	if _, _, err := lancerDossiers(t, c, o, OptionsDossiers{}); err != nil {
		t.Fatal(err)
	}
	o.OublierCommandes()
	sessions := o.Sessions()
	deux, neuf, un := uidsDossier(t, c, "Inbox", "deux")[0], uidsDossier(t, c, "Inbox", "neuf")[0], uidsDossier(t, c, "Inbox", "un")[0]
	acte, jete := uidsDossier(t, c, "Archive", "acte")[0], uidsDossier(t, c, "Deleted", "jete")[0]
	lus, err := LireEntetesListe(context.Background(), c, optEcriture(t, o), []uint32{deux, neuf, un, acte, jete, 4000000})
	if err != nil {
		t.Fatal(err)
	}
	if len(lus) != 5 || lus[deux].Desinscription != "<https://y.example/u?id=2>" || lus[deux].Poste == "" || lus[neuf].Desinscription != "<mailto:stop@y.example>" ||
		lus[un] != (imap.EntetesListe{}) || lus[acte].Poste != "" || lus[jete].Poste == "" {
		t.Fatalf("en-tetes : %+v", lus)
	}
	if o.Sessions() != sessions+1 {
		t.Fatalf("%d sessions, attendu une", o.Sessions()-sessions)
	}
	o.VerifierLectureSeule(t)
	cmds := strings.Join(o.Commandes(), "|")
	for _, attendu := range []string{`EXAMINE "Archive"`, `EXAMINE "Deleted"`, `EXAMINE "Inbox"`} {
		if !strings.Contains(cmds, attendu) {
			t.Fatalf("%s absent : %q", attendu, cmds)
		}
	}
	if strings.Contains(cmds, "BODY[") || strings.Contains(cmds, "SELECT") {
		t.Fatalf("lecture qui marquerait le message, ou dossier ouvert en ecriture : %q", cmds)
	}
	// Aucun message : pas de session.
	if lus, err = LireEntetesListe(context.Background(), c, optEcriture(t, o), []uint32{4000000}); err != nil || len(lus) != 0 || o.Sessions() != sessions+1 {
		t.Fatalf("aucun message : %+v %v", lus, err)
	}

	// Dossier renumerote, message parti, dossier disparu, message illisible.
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("Archive").UIDValidity = 99
		d := o.Dossier("Inbox")
		d.Illisibles = map[uint32]bool{9: true}
		for i, m := range d.Contenu {
			if m.UID == 1 {
				d.Contenu = append(d.Contenu[:i:i], d.Contenu[i+1:]...)
				break
			}
		}
		for i, x := range o.Dossiers {
			if x.Nom == "Deleted" {
				o.Dossiers = append(o.Dossiers[:i:i], o.Dossiers[i+1:]...)
				break
			}
		}
	})
	lus, err = LireEntetesListe(context.Background(), c, optEcriture(t, o), []uint32{deux, neuf, un, acte, jete})
	if err != nil || len(lus) != 1 || lus[deux].Poste == "" {
		t.Fatalf("apres changements : %+v %v", lus, err)
	}

	// Debit limite par le serveur, jeton refuse : rien n'est rendu a moitie.
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 50 })
	if lus, err = LireEntetesListe(context.Background(), c, optEcriture(t, o), []uint32{deux}); !LimiteDeDebit(err) || len(lus) != 0 {
		t.Fatalf("debit limite : %+v %v", lus, err)
	}
	o.Modifier(func(o *imaptest.Outlook) { o.Limites = 0 })
	mauvais := optEcriture(t, o)
	mauvais.Jeton = func(context.Context) (string, error) { return "PERIME", nil }
	if _, err = LireEntetesListe(context.Background(), c, mauvais, []uint32{deux}); !errors.Is(err, imap.ErrAuthentification) {
		t.Fatalf("jeton refuse : %v", err)
	}
	ctx, annuler := context.WithCancel(context.Background())
	annuler()
	if _, err = LireEntetesListe(ctx, c, optEcriture(t, o), []uint32{deux}); err == nil {
		t.Fatal("lecture apres arret")
	}
}
