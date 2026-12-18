package imaptest

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/louis49/purgatorius/internal/imap"
)

const structureApercu = `((("text" "plain" ("charset" "iso-8859-1") NIL NIL "base64" 60 2 NIL NIL NIL)` +
	`("text" "html" ("charset" "utf-8") NIL NIL "quoted-printable" 300 6 NIL NIL NIL) "alternative" ("boundary" "b2") NIL NIL)` +
	`("image" "png" NIL "<logo@x>" NIL "base64" 900 NIL ("inline" NIL) NIL)` +
	`("image" "jpeg" ("name" "IMG_0042.jpg") "<photo@x>" NIL "base64" 780000 NIL ("inline" ("filename" "IMG_0042.jpg")) NIL)` +
	`("application" "pdf" ("name" "=?utf-8?B?RmFjdHVyZSBuwrAgMTIucGRm?=") NIL NIL "base64" 48000 NIL ("attachment" ("filename*" "utf-8''Facture%20n%C2%B0%2012.pdf")) NIL)` +
	`("application" "zip" NIL NIL NIL "base64" 12000 NIL ("attachment" ("filename*0*" "iso-8859-1''Relev%E9%20" "filename*1" "annuel.zip")) NIL)` +
	` "mixed" ("boundary" "b1") NIL NIL)`

// boiteApercu : une boite dont chaque message exerce un cas de l'apercu.
func boiteApercu(t *testing.T) *Outlook {
	t.Helper()
	latin, err := charmap.ISO8859_1.NewEncoder().String("Bonjour,\r\n\r\nVoici le relevé de l'été.\r\nÀ bientôt\r\n")
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString([]byte(latin))
	long := strings.Repeat("Ligne de texte numéro un deux trois quatre.\r\n", 15000) // ~690 Ko
	jour := time.Date(2024, 3, 5, 9, 30, 0, 0, time.UTC)
	msg := func(uid uint32, objet string) Message {
		return Message{UID: uid, Taille: 5000, Date: jour, De: "Envoi <envoi@x.example>", Objet: objet}
	}
	brut := "From: a@x.example\r\nSubject: Sans structure\r\nContent-Type: multipart/mixed; boundary=b1\r\n\r\n" +
		"--b1\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nTexte du repli, re=C3=A7u.\r\n" +
		"--b1\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=\"repli.pdf\"\r\nContent-Transfer-Encoding: base64\r\n\r\nJVBERi0xLjQK\r\n--b1--\r\n"
	return &Outlook{
		Adresse: "moi@outlook.example", Jeton: "jeton-d-acces-0123456789",
		Dossiers: []DossierOutlook{{
			Nom: "Inbox", Attributs: `\HasNoChildren`, UIDValidity: 14,
			Contenu: []Message{
				msg(1, "Simple"), {UID: 2, Taille: 9000, Date: jour, De: "a@x.example", Objet: "Avec piece", PJ: 4000},
				msg(3, "Complet"), msg(4, "HTML seul"), msg(5, "Long"), msg(6, "Piece seule"),
				msg(7, "Sans structure"), msg(8, "Illisible"), msg(9, "Gros sans structure"),
			},
			SansStructure: map[uint32]bool{7: true, 9: true},
			Illisibles:    map[uint32]bool{8: true},
			Corps: map[uint32]CorpsOutlook{
				3: {Structure: structureApercu, Parties: map[string]string{
					"1.1": b64[:40] + "\r\n" + b64[40:] + "\r\n",
					"1.2": "<p>Version HTML, ne doit pas servir</p>",
				}},
				4: {Structure: `("text" "html" ("charset" "utf-8") NIL NIL "quoted-printable" 200 4 NIL NIL NIL)`, Parties: map[string]string{
					"1": "<html><head><style>p{color:red}</style></head><body><p>Votre colis est exp=C3=A9di=C3=A9.</p>" +
						"<p><a href=3D\"https://pistage.example/c?id=3D1\">Suivre</a><img src=3D\"https://pistage.example/p.gif\"></p></body></html>",
				}},
				5: {Structure: `("text" "plain" ("charset" "utf-8") NIL NIL "8bit" 690000 15000 NIL NIL NIL)`, Parties: map[string]string{"1": long}},
				6: {Structure: `("application" "pdf" ("name" "seul.pdf") NIL NIL "base64" 7000 NIL NIL NIL)`, Parties: map[string]string{"1": "JVBERi0xLjQK"}},
				7: {Parties: map[string]string{"": brut}},
				9: {Parties: map[string]string{"": "Subject: Gros\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + long}},
			},
		}},
	}
}

func ouvrirApercu(t *testing.T, o *Outlook) *imap.Client {
	t.Helper()
	c := o.Connecter(t)
	if err := c.AuthentifierOAuth(o.Adresse, o.Jeton); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Examiner("Inbox"); err != nil {
		t.Fatal(err)
	}
	o.OublierCommandes()
	return c
}

// Le texte et les pieces jointes, en deux lectures et rien d'autre : la
// structure, puis le debut de la partie texte, sans marquer le message lu.
func TestApercuTexteEtPieces(t *testing.T) {
	o := boiteApercu(t)
	c := ouvrirApercu(t, o)
	a, err := c.Apercu(2)
	if err != nil {
		t.Fatal(err)
	}
	if a.Texte != "Bonjour,\n\nCeci est le message « Avec piece ».\n\nBonne journée" || a.Tronque || a.DepuisHTML || a.Incomplet {
		t.Fatalf("texte : %+v", a)
	}
	if len(a.Pieces) != 1 || a.Pieces[0] != (imap.PieceJointe{Nom: "piece.pdf", Type: "pdf", Taille: 4000 * 57 / 78}) {
		t.Fatalf("pieces : %+v", a.Pieces)
	}
	cmds := o.Commandes()
	if len(cmds) != 2 || cmds[0] != "UID FETCH 2 (UID BODYSTRUCTURE)" || cmds[1] != "UID FETCH 2 (UID BODY.PEEK[1]<0.262144>)" {
		t.Fatalf("commandes : %q", cmds)
	}
	o.VerifierLectureSeule(t)

	// Sans piece jointe : une liste vide, pas nil (elle part en JSON).
	if a, err = c.Apercu(1); err != nil || a.Pieces == nil || len(a.Pieces) != 0 || !strings.Contains(a.Texte, "Simple") {
		t.Fatalf("message simple : %+v %v", a, err)
	}
}

// Message compose : la version texte (base64, iso-8859-1) est preferee a la
// version HTML ; les noms des pieces jointes sont decodes ; le logo integre
// sans nom n'est pas une piece jointe, la photo integree et nommee en est une
// (marquee comme telle).
func TestApercuMessageCompose(t *testing.T) {
	o := boiteApercu(t)
	c := ouvrirApercu(t, o)
	a, err := c.Apercu(3)
	if err != nil {
		t.Fatal(err)
	}
	if a.Texte != "Bonjour,\n\nVoici le relevé de l'été.\nÀ bientôt" || a.DepuisHTML {
		t.Fatalf("texte : %+v", a)
	}
	attendu := []imap.PieceJointe{{Nom: "IMG_0042.jpg", Type: "image", Taille: 780000 * 57 / 78, Integree: true},
		{Nom: "Facture n° 12.pdf", Type: "pdf", Taille: 48000 * 57 / 78}, {Nom: "Relevé annuel.zip", Type: "archive", Taille: 12000 * 57 / 78}}
	if len(a.Pieces) != 3 || a.Pieces[0] != attendu[0] || a.Pieces[1] != attendu[1] || a.Pieces[2] != attendu[2] {
		t.Fatalf("pieces : %+v", a.Pieces)
	}
	if cmds := o.Commandes(); len(cmds) != 2 || cmds[1] != "UID FETCH 3 (UID BODY.PEEK[1.1]<0.262144>)" {
		t.Fatalf("commandes : %q", cmds)
	}
}

// HTML seul : le texte sans balises, sans adresse de lien ni d'image.
func TestApercuHTMLSeul(t *testing.T) {
	c := ouvrirApercu(t, boiteApercu(t))
	a, err := c.Apercu(4)
	if err != nil {
		t.Fatal(err)
	}
	if a.Texte != "Votre colis est expédié.\n\nSuivre" || !a.DepuisHTML {
		t.Fatalf("texte : %+v", a)
	}
	if strings.Contains(a.Texte, "pistage") || strings.Contains(a.Texte, "color") {
		t.Fatalf("adresse ou style dans le texte : %q", a.Texte)
	}
}

// Texte long : seul le debut est demande au serveur, et le texte rendu est
// borne.
func TestApercuTexteLong(t *testing.T) {
	o := boiteApercu(t)
	c := ouvrirApercu(t, o)
	a, err := c.Apercu(5)
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(a.Texte); n == 0 || n > 20000 || !a.Tronque {
		t.Fatalf("texte de %d caracteres, tronque %v", n, a.Tronque)
	}
	if !strings.HasPrefix(a.Texte, "Ligne de texte numéro un") || !utf8.ValidString(a.Texte) {
		t.Fatalf("debut du texte : %q", a.Texte[:60])
	}
}

// Rien a lire : une piece jointe seule est listee, aucun contenu n'est
// telecharge.
func TestApercuPieceSeule(t *testing.T) {
	o := boiteApercu(t)
	c := ouvrirApercu(t, o)
	a, err := c.Apercu(6)
	if err != nil {
		t.Fatal(err)
	}
	if a.Texte != "" || len(a.Pieces) != 1 || a.Pieces[0].Nom != "seul.pdf" || a.Pieces[0].Taille != 7000*57/78 {
		t.Fatalf("apercu : %+v", a)
	}
	if cmds := o.Commandes(); len(cmds) != 1 {
		t.Fatalf("contenu demande alors qu'il n'y a pas de texte : %q", cmds)
	}
}

// Le message n'est plus dans le dossier ; le serveur ne sait pas le lire.
func TestApercuAbsentOuIllisible(t *testing.T) {
	c := ouvrirApercu(t, boiteApercu(t))
	if _, err := c.Apercu(999); !errors.Is(err, imap.ErrMessageAbsent) {
		t.Fatalf("message absent : %v", err)
	}
	var es *imap.ErreurServeur
	if _, err := c.Apercu(8); !errors.As(err, &es) || es.Statut != "NO" {
		t.Fatalf("message illisible : %v", err)
	}
	// La session reste utilisable.
	if a, err := c.Apercu(1); err != nil || a.Texte == "" {
		t.Fatalf("apres les echecs : %+v %v", a, err)
	}
}

// Structure refusee par le serveur (Exchange) : le debut du message brut est
// lu et decoupe ici.
func TestApercuSansStructure(t *testing.T) {
	o := boiteApercu(t)
	c := ouvrirApercu(t, o)
	a, err := c.Apercu(7)
	if err != nil {
		t.Fatal(err)
	}
	if a.Texte != "Texte du repli, reçu." || a.Incomplet || len(a.Pieces) != 1 || a.Pieces[0].Nom != "repli.pdf" {
		t.Fatalf("repli : %+v", a)
	}
	if cmds := o.Commandes(); len(cmds) != 2 || cmds[1] != "UID FETCH 7 (UID BODY.PEEK[]<0.262144>)" {
		t.Fatalf("commandes : %q", cmds)
	}
	o.VerifierLectureSeule(t)
	// Message plus gros que la lecture : signale comme incomplet.
	if a, err = c.Apercu(9); err != nil || !a.Incomplet || !a.Tronque || !strings.HasPrefix(a.Texte, "Ligne de texte") {
		t.Fatalf("gros message : incomplet %v, tronque %v, %v", a.Incomplet, a.Tronque, err)
	}
}
