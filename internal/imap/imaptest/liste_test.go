package imaptest

import (
	"errors"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/imap"
)

// En-tetes de desinscription : lus sans marquer le message, en-tete replie
// compris ; un message sans en-tete, un message absent.
func TestEntetesListe(t *testing.T) {
	jour := time.Date(2024, 3, 5, 9, 30, 0, 0, time.UTC)
	o := &Outlook{
		Adresse: "moi@outlook.example", Jeton: "jeton-d-acces-0123456789",
		Dossiers: []DossierOutlook{{
			Nom: "Inbox", Attributs: `\HasNoChildren`, UIDValidity: 14,
			Contenu: []Message{
				{UID: 1, Taille: 100, Date: jour, De: "lettre@a.example", Objet: "Lettre", Desabonnement: "<https://a.example/u?id=1>, <mailto:u@a.example>", UnClic: true},
				{UID: 2, Taille: 100, Date: jour, De: "lettre@b.example", Objet: "Repliee", Desabonnement: "<https://b.example/une/adresse/tres/longue/\r\n qui/continue?id=2>,\r\n\t<mailto:u@b.example>"},
				{UID: 3, Taille: 100, Date: jour, De: "ami@c.example", Objet: "Sans en-tete"},
				{UID: 4, Taille: 100, Date: jour, De: "x@d.example", Objet: "Illisible", Desabonnement: "<https://d.example/u>"},
			},
			Illisibles: map[uint32]bool{4: true},
		}},
	}
	c := ouvrirApercu(t, o)
	e, err := c.EntetesListe(1)
	if err != nil || e.Desinscription != "<https://a.example/u?id=1>, <mailto:u@a.example>" || e.Poste != "List-Unsubscribe=One-Click" {
		t.Fatalf("message 1 : %+v %v", e, err)
	}
	if cmds := o.Commandes(); len(cmds) != 1 || cmds[0] != "UID FETCH 1 (UID BODY.PEEK[HEADER.FIELDS (LIST-UNSUBSCRIBE LIST-UNSUBSCRIBE-POST)])" {
		t.Fatalf("commandes : %q", cmds)
	}
	o.VerifierLectureSeule(t)
	// En-tete replie : la valeur revient sur une ligne.
	if e, err = c.EntetesListe(2); err != nil || e.Desinscription != "<https://b.example/une/adresse/tres/longue/ qui/continue?id=2>, <mailto:u@b.example>" || e.Poste != "" {
		t.Fatalf("message 2 : %+v %v", e, err)
	}
	if e, err = c.EntetesListe(3); err != nil || e != (imap.EntetesListe{}) {
		t.Fatalf("message sans en-tete : %+v %v", e, err)
	}
	if _, err = c.EntetesListe(999); !errors.Is(err, imap.ErrMessageAbsent) {
		t.Fatalf("message absent : %v", err)
	}
	var es *imap.ErreurServeur
	if _, err = c.EntetesListe(4); !errors.As(err, &es) || es.Statut != "NO" {
		t.Fatalf("message illisible : %v", err)
	}
}
