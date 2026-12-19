package synchro

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/louis49/purgatorius/internal/cache"
	"github.com/louis49/purgatorius/internal/imap"
	"github.com/louis49/purgatorius/internal/imap/imaptest"
)

func optionsEcritureGmail(t *testing.T, o *imaptest.Outlook) Options {
	return Options{Adresse: "moi@gmail.example", MotDePasse: "abcd efgh ijkl mnop",
		Connecter: func(context.Context) (*imap.Client, error) { return o.Connecter(t), nil }}
}

func nombreMessages(t *testing.T, c *cache.Cache) int {
	t.Helper()
	n, err := c.Carte(cache.RequeteCarte{Axes: []string{"expediteur"}, Metrique: "nombre"})
	if err != nil {
		t.Fatal(err)
	}
	return n.Nombre
}

// La mise en spam d'une boite Gmail : de « Tous les messages » vers le dossier
// \Junk, chaque message reconnu par son X-GM-MSGID avant de partir.
func TestMettreEnSpamGmail(t *testing.T) {
	c, o := cacheTest(t), gmailTest()
	synchroGmail(t, c, o)
	opt := optionsEcritureGmail(t, o)
	ctx := context.Background()
	sessions := o.Sessions()
	// Le nombre confirme ne correspond pas : rien ne part, aucune session.
	if b, err := MettreEnSpamGmail(ctx, c, opt, []uint32{12, 15}, 3, nil); !errors.Is(err, ErrEcartCorbeille) || b.Deplaces != 0 {
		t.Fatalf("ecart : %+v %v", b, err)
	}
	// Rien de connu parmi les numeros donnes : rien a faire.
	if b, err := MettreEnSpamGmail(ctx, c, opt, []uint32{4000}, 0, nil); err != nil || b != (BilanCorbeille{}) {
		t.Fatalf("numeros inconnus : %+v %v", b, err)
	}
	if o.Sessions() != sessions {
		t.Fatalf("%d sessions ouvertes pour rien", o.Sessions()-sessions)
	}
	// Le message 15 a ete renumerote par Gmail (meme message, autre UID) : il
	// est retrouve par son X-GM-MSGID.
	o.Modifier(func(o *imaptest.Outlook) {
		d := o.Dossier(tousGmail)
		for i := range d.Contenu {
			if d.Contenu[i].UID == 15 {
				d.Contenu[i].UID = 31
			}
		}
	})
	var etapes []string
	o.OublierCommandes()
	b, err := MettreEnSpamGmail(ctx, c, opt, []uint32{12, 15, 12}, 2, func(etape string, faits, total int) {
		if len(etapes) == 0 || etapes[len(etapes)-1] != etape {
			etapes = append(etapes, etape)
		}
	})
	if err != nil || b.Deplaces != 2 || b.Taille != 7000 || b.Absents+b.Ambigus+b.Refuses != 0 {
		t.Fatalf("mise en spam : %+v %v", b, err)
	}
	if strings.Join(etapes, ",") != CorbeilleVerification+","+CorbeilleDeplacement {
		t.Fatalf("etapes annoncees : %v", etapes)
	}
	if e := o.Ecritures(); len(e) != 1 || e[0] != `UID MOVE 12,31 "[Gmail]/Spam"` {
		t.Fatalf("ecritures : %q", e)
	}
	cmds := strings.Join(o.Commandes(), "|")
	if !strings.Contains(cmds, `SELECT "`+tousGmail+`"`) || strings.Contains(cmds, "Corbeille") || strings.Contains(cmds, "STORE") || strings.Contains(cmds, "EXPUNGE") || strings.Contains(cmds, `"INBOX"`) {
		t.Fatalf("commandes : %q", cmds)
	}
	for _, recu := range o.MotsDePasseRecus() {
		if recu != "abcdefghijklmnop" {
			t.Fatalf("mot de passe recu : %q", recu)
		}
	}
	if len(o.Dossier("[Gmail]/Spam").Contenu) != 3 || len(o.Dossier(tousGmail).Contenu) != 2 || len(o.Dossier("[Gmail]/Corbeille").Contenu) != 0 {
		t.Fatal("fausse boite apres la mise en spam")
	}
	// Les messages partis sont sortis du cache.
	if n := nombreMessages(t, c); n != 2 {
		t.Fatalf("cache apres la mise en spam : %d messages", n)
	}
	// Un message au Purgatoire qui part au spam en sort aussi.
	if _, err := c.EnvoyerPurgatoire([]uint32{11}); err != nil {
		t.Fatal(err)
	}
	if b, err := MettreEnSpamGmail(ctx, c, opt, []uint32{11}, 1, nil); err != nil || b.Deplaces != 1 {
		t.Fatalf("message du Purgatoire : %+v %v", b, err)
	}
	if e, err := c.EtatDuPurgatoire(); err != nil || e.Nombre != 0 {
		t.Fatalf("purgatoire apres la mise en spam : %+v %v", e, err)
	}
}

func TestMettreEnSpamGmailRefus(t *testing.T) {
	c, o := cacheTest(t), gmailTest()
	synchroGmail(t, c, o)
	opt := optionsEcritureGmail(t, o)
	ctx := context.Background()
	// Le serveur ne designe aucun dossier comme son spam : un dossier nomme
	// « Spam » n'en est pas un.
	o.Modifier(func(o *imaptest.Outlook) { o.Dossier("[Gmail]/Spam").Attributs = `\HasNoChildren` })
	if b, err := MettreEnSpamGmail(ctx, c, opt, []uint32{12}, 1, nil); !errors.Is(err, ErrIndesirablesAbsent) || b.Deplaces != 0 {
		t.Fatalf("sans dossier \\Junk : %+v %v", b, err)
	}
	// La boite a ete renumerotee depuis la synchro.
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossier("[Gmail]/Spam").Attributs = `\HasNoChildren \Junk`
		o.Dossier(tousGmail).UIDValidity = 70
	})
	if b, err := MettreEnSpamGmail(ctx, c, opt, []uint32{12}, 1, nil); !errors.Is(err, ErrNumerotation) || b.Deplaces != 0 {
		t.Fatalf("boite renumerotee : %+v %v", b, err)
	}
	// Le serveur n'annonce pas MOVE.
	o.Modifier(func(o *imaptest.Outlook) {
		o.Dossier(tousGmail).UIDValidity = 7
		o.Capacites = "UIDPLUS ID"
	})
	if b, err := MettreEnSpamGmail(ctx, c, opt, []uint32{12}, 1, nil); err == nil || b.Deplaces != 0 {
		t.Fatalf("sans MOVE : %+v %v", b, err)
	}
	if e := o.Ecritures(); len(e) != 0 {
		t.Fatalf("ecritures : %q", e)
	}
	if n := nombreMessages(t, c); n != 4 {
		t.Fatalf("cache : %d messages", n)
	}
	// La corbeille d'origine garde sa destination : le dossier \Trash.
	o.Modifier(func(o *imaptest.Outlook) { o.Capacites = "" })
	if _, err := c.EnvoyerPurgatoire([]uint32{12}); err != nil {
		t.Fatal(err)
	}
	if b, err := MettreALaCorbeille(ctx, c, opt, 1, nil); err != nil || b.Deplaces != 1 {
		t.Fatalf("corbeille : %+v %v", b, err)
	}
	if e := o.Ecritures(); len(e) != 1 || e[0] != `UID MOVE 12 "[Gmail]/Corbeille"` {
		t.Fatalf("ecritures de la corbeille : %q", e)
	}
}

// Une boite a dossiers ne passe pas par la mise en spam de Gmail : son mot de
// passe ne partirait de toute facon pas vers Gmail, et rien n'est tente.
func TestMettreEnSpamGmailAutreBoite(t *testing.T) {
	c := cacheTest(t)
	o := gmailTest()
	sessions := o.Sessions()
	// Cache jamais synchronise comme une boite Gmail.
	if b, err := MettreEnSpamGmail(context.Background(), c, optionsEcritureGmail(t, o), []uint32{12}, 1, nil); !errors.Is(err, ErrLectureSeule) || b.Deplaces != 0 {
		t.Fatalf("cache qui n'est pas celui d'une boite Gmail : %+v %v", b, err)
	}
	if o.Sessions() != sessions {
		t.Fatal("une session a ete ouverte")
	}
}
