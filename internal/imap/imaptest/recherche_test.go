package imaptest

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/louis49/purgatorius/internal/imap"
)

func boiteRecherche() *Outlook {
	jour := time.Date(2024, 3, 5, 9, 30, 0, 0, time.UTC)
	texte := func(s string) CorpsOutlook {
		return CorpsOutlook{Structure: `("text" "plain" ("charset" "utf-8") NIL NIL "8bit" 10 1 NIL NIL NIL)`, Parties: map[string]string{"1": s}}
	}
	return &Outlook{
		Adresse: "moi@outlook.example", Jeton: "jeton-d-acces-0123456789",
		Dossiers: []DossierOutlook{{
			Nom: "Inbox", Attributs: `\HasNoChildren`, UIDValidity: 14,
			Contenu: []Message{
				{UID: 1, Taille: 100, Date: jour, De: "a@x.example", Objet: "Commande"},
				{UID: 2, Taille: 100, Date: jour, De: "b@x.example", Objet: "Bonjour"},
				{UID: 3, Taille: 100, Date: jour, De: "c@x.example", Objet: "Compte rendu"},
				{UID: 4, Taille: 100, Date: jour, De: "d@x.example", Objet: "Divers"},
			},
			Corps: map[uint32]CorpsOutlook{
				1: texte("Votre FACTURE est jointe a ce message.\r\n"),
				2: texte("Rien a signaler.\r\n"),
				3: texte("Compte rendu de la réunion : la facture du traiteur est payée.\r\n"),
				4: texte(`Il a dit "bonjour" puis c:\dossier\fichier.` + "\r\n"),
			},
		}},
	}
}

func egaux(a []uint32, b ...uint32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Recherche dans le texte, en ASCII : une commande SEARCH BODY, tous les mots
// exiges, sans egard a la casse ; guillemets et barres obliques echappes.
func TestRechercherCorpsASCII(t *testing.T) {
	o := boiteRecherche()
	c := ouvrirApercu(t, o)
	uids, err := c.RechercherCorps([]string{"facture"})
	if err != nil || !egaux(uids, 1, 3) {
		t.Fatalf("un mot : %v %v", uids, err)
	}
	if uids, err = c.RechercherCorps([]string{"facture", "traiteur"}); err != nil || !egaux(uids, 3) {
		t.Fatalf("deux mots : %v %v", uids, err)
	}
	if uids, err = c.RechercherCorps([]string{"introuvable"}); err != nil || len(uids) != 0 {
		t.Fatalf("aucun resultat : %v %v", uids, err)
	}
	if uids, err = c.RechercherCorps([]string{`"bonjour"`, `c:\dossier`}); err != nil || !egaux(uids, 4) {
		t.Fatalf("guillemets et barres : %v %v", uids, err)
	}
	cmds := o.Commandes()
	if cmds[0] != `UID SEARCH BODY "facture"` || cmds[1] != `UID SEARCH BODY "facture" BODY "traiteur"` || cmds[3] != `UID SEARCH BODY "\"bonjour\"" BODY "c:\\dossier"` {
		t.Fatalf("commandes : %q", cmds)
	}
	o.VerifierLectureSeule(t)
	for _, mots := range [][]string{nil, {""}, {"a\r\nb LOGOUT"}} {
		if _, err := c.RechercherCorps(mots); err == nil {
			t.Fatalf("recherche invalide acceptee : %q", mots)
		}
	}
	if n := len(o.Commandes()); n != 4 {
		t.Fatalf("une recherche invalide a ete envoyee : %q", o.Commandes()[4:])
	}
}

// Mot accentue : envoye en UTF-8 (litteral) ; un serveur comme Exchange le
// refuse, ce qui est signale et retenu pour la suite de la session.
func TestRechercherCorpsAccents(t *testing.T) {
	o := boiteRecherche()
	c := ouvrirApercu(t, o)
	if _, err := c.RechercherCorps([]string{"réunion"}); !errors.Is(err, imap.ErrJeuDeCaracteres) {
		t.Fatalf("refus attendu : %v", err)
	}
	if _, err := c.RechercherCorps([]string{"payée"}); !errors.Is(err, imap.ErrJeuDeCaracteres) {
		t.Fatalf("second refus attendu : %v", err)
	}
	if cmds := o.Commandes(); len(cmds) != 1 || !strings.HasPrefix(cmds[0], "UID SEARCH CHARSET UTF-8 BODY {") {
		t.Fatalf("le refus n'a pas ete retenu : %q", cmds)
	}
	// La session reste utilisable, en ASCII.
	if uids, err := c.RechercherCorps([]string{"reunion"}); err != nil || len(uids) != 0 {
		t.Fatalf("ASCII apres le refus : %v %v", uids, err)
	}
	o.Modifier(func(o *Outlook) { o.RechercheSansAccents = true })
	if uids, err := c.RechercherCorps([]string{"reunion", "payee"}); err != nil || !egaux(uids, 3) {
		t.Fatalf("index sans accents : %v %v", uids, err)
	}

	// Serveur qui accepte l'UTF-8 : un litteral par mot.
	o = boiteRecherche()
	o.RechercheUTF8 = true
	c = ouvrirApercu(t, o)
	uids, err := c.RechercherCorps([]string{"réunion", "facture", "payée"})
	if err != nil || !egaux(uids, 3) {
		t.Fatalf("UTF-8 accepte : %v %v", uids, err)
	}
	if cmds := o.Commandes(); len(cmds) != 1 || cmds[0] != "UID SEARCH CHARSET UTF-8 BODY réunion BODY facture BODY payée" {
		t.Fatalf("commandes : %q", cmds)
	}
	o.VerifierLectureSeule(t)
	if uids, err = c.RechercherCorps([]string{"Réunion"}); err != nil || !egaux(uids, 3) {
		t.Fatalf("seconde recherche UTF-8 : %v %v", uids, err)
	}
}

// Dossier ou la recherche est refusee : l'erreur du serveur remonte.
func TestRechercherCorpsRefus(t *testing.T) {
	o := boiteRecherche()
	o.Dossiers[0].RefusRecherche = true
	c := ouvrirApercu(t, o)
	var es *imap.ErreurServeur
	if _, err := c.RechercherCorps([]string{"facture"}); !errors.As(err, &es) || es.Statut != "NO" {
		t.Fatalf("refus : %v", err)
	}
}
