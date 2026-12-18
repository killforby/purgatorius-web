package imaptest

import (
	"errors"
	"strings"
	"testing"

	"github.com/louis49/purgatorius/internal/imap"
)

// Lecture d'un message entier : une seule commande, qui ne marque pas le
// message, et jamais plus que la taille acceptee.
func TestBrut(t *testing.T) {
	o := boiteApercu(t)
	c := ouvrirApercu(t, o)

	// Le message que le dossier fournit tel quel.
	brut, err := c.Brut(7, 1<<20)
	if err != nil || !strings.HasPrefix(string(brut), "From: a@x.example\r\nSubject: Sans structure\r\n") || !strings.HasSuffix(string(brut), "--b1--\r\n") {
		t.Fatalf("message entier : %q %v", brut, err)
	}
	if cmds := o.Commandes(); len(cmds) != 1 || cmds[0] != "UID FETCH 7 (UID BODY.PEEK[]<0.1048577>)" {
		t.Fatalf("commandes : %q", cmds)
	}
	o.VerifierLectureSeule(t)
	// Un message ordinaire : ses en-tetes puis son texte.
	brut, err = c.Brut(1, 1<<20)
	if err != nil || !strings.HasPrefix(string(brut), "From: Envoi <envoi@x.example>\r\n") || !strings.Contains(string(brut), "\r\nSubject: Simple\r\n") || !strings.Contains(string(brut), "\r\n\r\nBonjour,") {
		t.Fatalf("message ordinaire : %q %v", brut, err)
	}

	// La taille acceptee, a l'octet pres.
	taille := len(brut)
	if b, err := c.Brut(1, taille); err != nil || len(b) != taille {
		t.Fatalf("message de la taille acceptee : %d octets, %v", len(b), err)
	}
	if b, err := c.Brut(1, taille-1); !errors.Is(err, imap.ErrTropGros) || b != nil {
		t.Fatalf("message d'un octet de trop : %d octets, %v", len(b), err)
	}
	// Le serveur n'envoie jamais plus que la taille acceptee et un octet :
	// un tres gros message est refuse sans etre lu en entier.
	if b, err := c.Brut(9, 1000); !errors.Is(err, imap.ErrTropGros) || b != nil {
		t.Fatalf("gros message : %d octets, %v", len(b), err)
	}
	avant := c.Octets()
	if _, err := c.Brut(9, 1000); !errors.Is(err, imap.ErrTropGros) {
		t.Fatal(err)
	}
	if lus := c.Octets() - avant; lus > 2000 {
		t.Fatalf("%d octets lus pour un message refuse a 1000", lus)
	}

	// Message absent du dossier, message que le serveur refuse de donner.
	if b, err := c.Brut(999, 1<<20); !errors.Is(err, imap.ErrMessageAbsent) || b != nil {
		t.Fatalf("message absent : %q %v", b, err)
	}
	var es *imap.ErreurServeur
	if _, err := c.Brut(8, 1<<20); !errors.As(err, &es) || es.Statut != "NO" {
		t.Fatalf("message illisible : %v", err)
	}
	// Tailles hors bornes : aucune commande.
	n := len(o.Commandes())
	for _, max := range []int{0, -1, 64 << 20, 1 << 30} {
		if _, err := c.Brut(1, max); err == nil || errors.Is(err, imap.ErrTropGros) || errors.Is(err, imap.ErrMessageAbsent) {
			t.Errorf("taille maximale %d : %v", max, err)
		}
	}
	if len(o.Commandes()) != n {
		t.Fatal("commande envoyee pour une taille hors bornes")
	}
	// La session reste utilisable.
	if b, err := c.Brut(1, 1<<20); err != nil || len(b) != taille {
		t.Fatalf("apres les echecs : %d octets, %v", len(b), err)
	}
}
