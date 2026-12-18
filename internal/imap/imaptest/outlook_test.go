package imaptest

import (
	"errors"
	"strings"
	"testing"

	"github.com/louis49/purgatorius/internal/imap"
)

func boiteOutlook() *Outlook {
	return &Outlook{
		Adresse: "moi@outlook.example", Jeton: "jeton-d-acces-0123456789",
		Dossiers: []DossierOutlook{
			{Nom: "Inbox", Attributs: `\Marked \HasNoChildren`, Messages: 120, UIDValidity: 14},
			{Nom: "Sent", Attributs: `\HasNoChildren \Sent`, Messages: 30, UIDValidity: 15},
			{Nom: "Deleted", Attributs: `\HasNoChildren \Trash`, Messages: 7, UIDValidity: 16},
			{Nom: "Re&AOc-us 2024", Attributs: `\HasNoChildren`, Messages: 4, UIDValidity: 17}, // « Reçus 2024 »
		},
	}
}

// La session XOAUTH2 complete : reponse SASL jointe a la commande (SASL-IR),
// dossiers lus avec leurs attributs et leur separateur, noms accentues
// decodes, comptage par STATUS. Rien d'autre que des commandes de lecture.
func TestOutlookSessionXOAUTH2(t *testing.T) {
	o := boiteOutlook()
	c := o.Connecter(t)
	if err := c.AuthentifierOAuth("moi@outlook.example", "jeton-d-acces-0123456789"); err != nil {
		t.Fatal(err)
	}
	if !c.Capacite("MOVE") || c.Capacite("X-GM-EXT-1") || c.Capacite("CONDSTORE") {
		t.Fatalf("capacites : %v", c.Capacites())
	}
	ds, err := c.Dossiers()
	if err != nil || len(ds) != 4 {
		t.Fatalf("dossiers : %+v %v", ds, err)
	}
	if ds[0].Nom != "Inbox" || ds[0].Separateur != "/" || !ds[2].Special(`\Trash`) || ds[3].Nom != "Reçus 2024" {
		t.Fatalf("dossiers : %+v", ds)
	}
	for i, attendu := range []int{120, 30, 7, 4} {
		n, err := c.NombreMessages(ds[i].Nom)
		if err != nil || n != attendu {
			t.Fatalf("%s : %d messages (%v), attendu %d", ds[i].Nom, n, err, attendu)
		}
	}
	et, err := c.Examiner("Reçus 2024")
	if err != nil || et.Existe != 4 || et.UIDValidity != 17 || et.HighestModSeq != 0 {
		t.Fatalf("examiner : %+v %v", et, err)
	}
	o.VerifierLectureSeule(t)
	if cmds := o.Commandes(); cmds[0] != "CAPABILITY" || cmds[1] != "AUTHENTICATE XOAUTH2" || cmds[2] != "CAPABILITY" {
		t.Fatalf("debut de session : %q", cmds)
	}
	for _, cmd := range o.Commandes() {
		if strings.HasPrefix(cmd, "LOGIN") {
			t.Fatalf("LOGIN envoye a un serveur OAuth : %q", cmd)
		}
	}
}

// Sans SASL-IR, la reponse SASL attend le defi « + » du serveur.
func TestOutlookSansSASLIR(t *testing.T) {
	o := boiteOutlook()
	o.SansSASLIR = true
	c := o.Connecter(t)
	if err := c.AuthentifierOAuth("moi@outlook.example", "jeton-d-acces-0123456789"); err != nil {
		t.Fatal(err)
	}
	if ds, err := c.Dossiers(); err != nil || len(ds) != 4 {
		t.Fatalf("dossiers : %+v %v", ds, err)
	}
}

// Un jeton refuse donne ErrAuthentification, avec ou sans defi d'erreur, et
// ni le jeton ni la reponse SASL (que ce faux serveur recopie dans son refus)
// n'apparaissent dans l'erreur.
func TestOutlookJetonRefuseSansFuite(t *testing.T) {
	for _, cas := range []struct {
		nom              string
		sansIR, avecDefi bool
		adresse          string
	}{
		{nom: "refus direct", adresse: "moi@outlook.example"},
		{nom: "defi d'erreur", avecDefi: true, adresse: "moi@outlook.example"},
		{nom: "sans SASL-IR, defi d'erreur", sansIR: true, avecDefi: true, adresse: "moi@outlook.example"},
		{nom: "autre boite", adresse: "autre@outlook.example"},
	} {
		o := boiteOutlook()
		o.SansSASLIR, o.DefiErreur = cas.sansIR, cas.avecDefi
		jeton := "mauvais-jeton-SECRET-987654321"
		if cas.nom == "autre boite" {
			jeton = o.Jeton // bon jeton, mais pour une autre adresse
		}
		c := o.Connecter(t)
		err := c.AuthentifierOAuth(cas.adresse, jeton)
		if !errors.Is(err, imap.ErrAuthentification) {
			t.Fatalf("%s : erreur attendue ErrAuthentification, obtenu %v", cas.nom, err)
		}
		if strings.Contains(err.Error(), jeton) || strings.Contains(err.Error(), "SECRET") {
			t.Fatalf("%s : le jeton apparait dans l'erreur : %v", cas.nom, err)
		}
		if len(err.Error()) > 600 {
			t.Fatalf("%s : erreur trop longue (reponse SASL recopiee ?) : %v", cas.nom, err)
		}
		if cas.avecDefi && !strings.Contains(err.Error(), `"status":"400"`) {
			t.Fatalf("%s : motif du serveur absent de l'erreur : %v", cas.nom, err)
		}
		// La session refusee ne donne acces a rien.
		if _, err := c.Dossiers(); err == nil {
			t.Fatalf("%s : dossiers listes sans authentification", cas.nom)
		}
	}
}

func TestOutlookSansXOAUTH2(t *testing.T) {
	o := boiteOutlook()
	o.SansXOAUTH2 = true
	c := o.Connecter(t)
	if err := c.AuthentifierOAuth("moi@outlook.example", "x"); !errors.Is(err, imap.ErrSansXOAUTH2) {
		t.Fatalf("erreur attendue ErrSansXOAUTH2, obtenu %v", err)
	}
	for _, cmd := range o.Commandes() {
		if strings.HasPrefix(cmd, "AUTHENTICATE") {
			t.Fatal("jeton envoye a un serveur qui n'annonce pas XOAUTH2")
		}
	}
}

func TestOutlookIdentifiantsInvalides(t *testing.T) {
	for _, cas := range [][2]string{{"", "jeton"}, {"moi@outlook.example", ""}, {"moi@outlook.example", "je\r\nton"}, {"moi\x01@outlook.example", "jeton"}} {
		o := boiteOutlook()
		c := o.Connecter(t)
		if err := c.AuthentifierOAuth(cas[0], cas[1]); err == nil {
			t.Fatalf("identifiants %q acceptes", cas)
		}
		if len(o.Commandes()) != 0 {
			t.Fatalf("identifiants %q : commandes envoyees %q", cas, o.Commandes())
		}
	}
}

// Le mot de passe (LOGIN) est refuse, comme par Outlook.com depuis 2024.
func TestOutlookRefuseLeMotDePasse(t *testing.T) {
	o := boiteOutlook()
	c := o.Connecter(t)
	if err := c.Authentifier("moi@outlook.example", "motdepasse"); !errors.Is(err, imap.ErrAuthentification) {
		t.Fatalf("erreur attendue ErrAuthentification, obtenu %v", err)
	}
}
