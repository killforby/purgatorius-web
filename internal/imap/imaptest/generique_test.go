package imaptest

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/louis49/purgatorius/internal/imap"
)

// boiteGenerique : une boite IMAP ordinaire, a la maniere d'Orange : dossiers
// speciaux sous INBOX, sans attribut special-use, connexion par mot de passe.
func boiteGenerique() *Outlook {
	return &Outlook{
		Adresse: "moi@orange.example", MotDePasse: "Motdepasse-123",
		Accueil: "IMAP4 server ready", Capacites: "UIDPLUS MOVE NAMESPACE CHILDREN IDLE",
		Dossiers: []DossierOutlook{
			{Nom: "INBOX", Attributs: `\HasChildren`, Messages: 80, UIDValidity: 31},
			{Nom: "INBOX/OUTBOX", Attributs: `\HasNoChildren`, Messages: 12, UIDValidity: 32},
			{Nom: "INBOX/TRASH", Attributs: `\HasNoChildren`, Messages: 5, UIDValidity: 33},
		},
	}
}

// Connexion par mot de passe, mecanisme par mecanisme : PLAIN avec la reponse
// jointe (SASL-IR), PLAIN apres le defi, LOGIN entre guillemets, LOGIN en
// litteraux. Le mot de passe arrive toujours tel qu'il a ete saisi, espaces et
// accents compris, et la session authentifiee lit les dossiers.
func TestAuthentifierMotDePasse(t *testing.T) {
	cas := []struct {
		nom, motDePasse    string
		sansIR, sansPlain  bool
		premiere, deuxieme string // commandes attendues apres CAPABILITY
	}{
		{nom: "PLAIN avec SASL-IR", motDePasse: "Motdepasse-123", premiere: "AUTHENTICATE PLAIN"},
		{nom: "PLAIN apres defi", motDePasse: "Motdepasse-123", sansIR: true, premiere: "AUTHENTICATE PLAIN"},
		{nom: "PLAIN, espaces et accents", motDePasse: "  été  2024 à Sète ", premiere: "AUTHENTICATE PLAIN"},
		{nom: "LOGIN entre guillemets", motDePasse: `a "b" \c  d `, sansPlain: true, premiere: "LOGIN"},
		{nom: "LOGIN en litteraux", motDePasse: " mot de passe é ç ", sansPlain: true, premiere: "LOGIN", deuxieme: "LOGIN (litteraux)"},
	}
	for _, x := range cas {
		t.Run(x.nom, func(t *testing.T) {
			o := boiteGenerique()
			o.MotDePasse, o.SansSASLIR, o.SansPlain = x.motDePasse, x.sansIR, x.sansPlain
			c := o.Connecter(t)
			if err := c.AuthentifierMotDePasse("moi@orange.example", x.motDePasse); err != nil {
				t.Fatal(err)
			}
			if recus := o.MotsDePasseRecus(); len(recus) != 1 || recus[0] != x.motDePasse {
				t.Fatalf("mot de passe recu : %q, attendu %q", recus, x.motDePasse)
			}
			attendues := []string{"CAPABILITY", x.premiere, "CAPABILITY"}
			if x.deuxieme != "" {
				attendues = []string{"CAPABILITY", x.premiere, x.deuxieme, "CAPABILITY"}
			}
			if cmds := o.Commandes(); !slices.Equal(cmds, attendues) {
				t.Fatalf("debut de session : %q, attendu %q", cmds, attendues)
			}
			if !c.Capacite("MOVE") || c.Capacite("AUTH=XOAUTH2") {
				t.Fatalf("capacites : %v", c.Capacites())
			}
			if c.Accueil != "IMAP4 server ready" {
				t.Errorf("accueil : %q", c.Accueil)
			}
			ds, err := c.Dossiers()
			if err != nil || len(ds) != 3 || ds[1].Nom != "INBOX/OUTBOX" || ds[1].Separateur != "/" {
				t.Fatalf("dossiers : %+v %v", ds, err)
			}
			o.VerifierLectureSeule(t)
		})
	}
}

// Un identifiant accentue part en litteral lui aussi, meme avec un mot de
// passe en ASCII.
func TestAuthentifierMotDePasseIdentifiantAccentue(t *testing.T) {
	o := boiteGenerique()
	o.Identifiant, o.SansPlain = "josé.martin", true
	if err := o.Connecter(t).AuthentifierMotDePasse("josé.martin", "Motdepasse-123"); err != nil {
		t.Fatal(err)
	}
	if cmds := o.Commandes(); !slices.Equal(cmds, []string{"CAPABILITY", "LOGIN", "LOGIN (litteraux)", "CAPABILITY"}) {
		t.Fatalf("commandes : %q", cmds)
	}
}

// L'identifiant de connexion n'est pas toujours l'adresse.
func TestAuthentifierMotDePasseIdentifiant(t *testing.T) {
	for _, sansPlain := range []bool{false, true} {
		o := boiteGenerique()
		o.Identifiant, o.SansPlain = "prenom.nom", sansPlain
		if err := o.Connecter(t).AuthentifierMotDePasse("moi@orange.example", "Motdepasse-123"); !errors.Is(err, imap.ErrAuthentification) {
			t.Fatalf("sansPlain=%v, adresse a la place de l'identifiant : %v", sansPlain, err)
		}
		if err := o.Connecter(t).AuthentifierMotDePasse("prenom.nom", "Motdepasse-123"); err != nil {
			t.Fatalf("sansPlain=%v, identifiant : %v", sansPlain, err)
		}
	}
}

// Un mot de passe refuse : ErrAuthentification, et ni le mot de passe ni la
// reponse SASL ne restent dans le texte de l'erreur, meme quand le serveur les
// recopie. Un seul essai : pas de second mecanisme tente apres un refus.
func TestAuthentifierMotDePasseRefuse(t *testing.T) {
	for _, x := range []struct {
		nom                string
		sansIR, sansPlain  bool
		faux, apresRefusOK string
	}{
		{nom: "PLAIN", faux: "Mauvais-mot-de-passe"},
		{nom: "PLAIN apres defi", sansIR: true, faux: "Mauvais-mot-de-passe"},
		{nom: "LOGIN", sansPlain: true, faux: "Mauvais-mot-de-passe"},
		{nom: "LOGIN en litteraux", sansPlain: true, faux: "mauvais é"},
	} {
		t.Run(x.nom, func(t *testing.T) {
			o := boiteGenerique()
			o.SansSASLIR, o.SansPlain = x.sansIR, x.sansPlain
			c := o.Connecter(t)
			err := c.AuthentifierMotDePasse("moi@orange.example", x.faux)
			if !errors.Is(err, imap.ErrAuthentification) {
				t.Fatalf("erreur : %v", err)
			}
			if strings.Contains(err.Error(), x.faux) || strings.Contains(err.Error(), "AG1vaUBvcmFuZ2U") {
				t.Fatalf("secret dans l'erreur : %v", err)
			}
			if !strings.Contains(err.Error(), "AUTHENTICATIONFAILED") {
				t.Errorf("le motif du serveur a disparu : %v", err)
			}
			if cmds := o.Commandes(); len(cmds) != 2 && !(len(cmds) == 3 && cmds[2] == "LOGIN (litteraux)") {
				t.Fatalf("commandes apres un refus : %q", cmds)
			}
		})
	}
}

// Un serveur qui n'accepte aucun mot de passe (LOGINDISABLED, pas de PLAIN) :
// rien n'est envoye. Et des identifiants impossibles ne partent pas du tout.
func TestAuthentifierMotDePasseImpossible(t *testing.T) {
	o := boiteGenerique()
	o.SansPlain, o.LoginInterdit = true, true
	if err := o.Connecter(t).AuthentifierMotDePasse("moi@orange.example", "Motdepasse-123"); !errors.Is(err, imap.ErrSansMotDePasse) {
		t.Fatalf("LOGINDISABLED : %v", err)
	}
	if cmds := o.Commandes(); !slices.Equal(cmds, []string{"CAPABILITY"}) || len(o.MotsDePasseRecus()) != 0 {
		t.Fatalf("commandes : %q", cmds)
	}
	// PLAIN reste possible meme si LOGIN est interdit.
	o = boiteGenerique()
	o.LoginInterdit = true
	if err := o.Connecter(t).AuthentifierMotDePasse("moi@orange.example", "Motdepasse-123"); err != nil {
		t.Fatalf("PLAIN avec LOGINDISABLED : %v", err)
	}

	for _, x := range [][2]string{{"", "x"}, {"moi@orange.example", ""}, {"moi@orange.example", "a\r\nb"}, {"moi\n@orange.example", "x"}, {"moi@orange.example", "a\x00b"}} {
		o := boiteGenerique()
		if err := o.Connecter(t).AuthentifierMotDePasse(x[0], x[1]); err == nil || errors.Is(err, imap.ErrAuthentification) {
			t.Errorf("%q / %q : %v", x[0], x[1], err)
		}
		if len(o.Commandes()) != 0 {
			t.Errorf("%q / %q : commandes envoyees %q", x[0], x[1], o.Commandes())
		}
	}
}

// Le serveur generique refuse XOAUTH2, et le faux serveur Outlook refuse
// toujours les mots de passe.
func TestGeneriqueSansOAuth(t *testing.T) {
	o := boiteGenerique()
	if err := o.Connecter(t).AuthentifierOAuth("moi@orange.example", "jeton"); !errors.Is(err, imap.ErrSansXOAUTH2) {
		t.Fatalf("XOAUTH2 sur un serveur generique : %v", err)
	}
	ms := boiteOutlook()
	if err := ms.Connecter(t).AuthentifierMotDePasse("moi@outlook.example", "jeton-d-acces-0123456789"); err == nil {
		t.Fatal("mot de passe accepte par le faux serveur Outlook")
	}
}

// Avec CONDSTORE, EXAMINE le demande et lit HIGHESTMODSEQ ; le separateur
// rendu par LIST est celui du serveur.
func TestGeneriqueCondstoreEtSeparateur(t *testing.T) {
	o := boiteGenerique()
	o.Capacites, o.Separateur = "UIDPLUS MOVE CONDSTORE ENABLE", "."
	o.Dossiers[1].Nom = "INBOX.Sent"
	c := o.Connecter(t)
	if err := c.AuthentifierMotDePasse("moi@orange.example", "Motdepasse-123"); err != nil {
		t.Fatal(err)
	}
	ds, err := c.Dossiers()
	if err != nil || ds[1].Nom != "INBOX.Sent" || ds[1].Separateur != "." {
		t.Fatalf("dossiers : %+v %v", ds, err)
	}
	et, err := c.Examiner("INBOX.Sent")
	if err != nil || et.Existe != 12 || et.HighestModSeq != 1 {
		t.Fatalf("examiner : %+v %v", et, err)
	}
	if cmds := o.Commandes(); cmds[len(cmds)-1] != `EXAMINE "INBOX.Sent" (CONDSTORE)` {
		t.Fatalf("commandes : %q", cmds)
	}
}
