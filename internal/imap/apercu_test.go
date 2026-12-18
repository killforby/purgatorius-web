package imap

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// structureDe lit un BODYSTRUCTURE ecrit comme le serveur l'envoie.
func structureDe(t *testing.T, s string) noeud {
	t.Helper()
	_, e := lire(t, "* 1 FETCH (UID 1 BODYSTRUCTURE "+s+")\r\n")
	return e[2].l[3]
}

const structureComplete = `((("text" "plain" ("charset" "iso-8859-1") NIL NIL "base64" 60 2 NIL NIL NIL)` +
	`("text" "html" ("charset" "utf-8") NIL NIL "quoted-printable" 300 6 NIL NIL NIL) "alternative" ("boundary" "b2") NIL NIL)` +
	`("image" "png" NIL "<logo@x>" NIL "base64" 900 NIL ("inline" NIL) NIL)` +
	`("application" "pdf" ("name" "=?utf-8?B?RmFjdHVyZSBuwrAgMTIucGRm?=") NIL NIL "base64" 48000 NIL ("attachment" ("filename*" "utf-8''Facture%20n%C2%B0%2012.pdf")) NIL)` +
	`("application" "vnd.openxmlformats-officedocument.spreadsheetml.sheet" NIL NIL NIL "base64" 12000 NIL ("attachment" ("filename*0*" "iso-8859-1''Relev%E9%20" "filename*1" "annuel.xlsx")) NIL)` +
	`("message" "rfc822" NIL NIL NIL "7bit" 5000 ("Mon, 1 Jan 2024 10:00:00 +0000" "Sujet" NIL NIL NIL NIL NIL NIL NIL NIL) ("text" "plain" NIL NIL NIL "7bit" 10 1 NIL NIL NIL) 40 NIL ("attachment" ("filename" "transfert.eml")) NIL)` +
	`("text" "plain" ("charset" "utf-8" "name" "notes.txt") NIL NIL "7bit" 20 1 NIL ("attachment" ("filename" "notes.txt")) NIL)` +
	` "mixed" ("boundary" "b1") NIL NIL)`

// Les feuilles sont numerotees comme IMAP ; un message joint est une feuille
// (on n'y entre pas) ; les noms de fichier sont decodes.
func TestFeuillesDe(t *testing.T) {
	var f []partieMIME
	feuillesDe(structureDe(t, structureComplete), "", &f)
	var vu []string
	for _, p := range f {
		vu = append(vu, p.chemin+" "+p.typ+"/"+p.sous+" ["+p.nom+"]")
	}
	attendu := []string{
		"1.1 text/plain []", "1.2 text/html []", "2 image/png []", "3 application/pdf [Facture n° 12.pdf]",
		"4 application/vnd.openxmlformats-officedocument.spreadsheetml.sheet [Relevé annuel.xlsx]",
		"5 message/rfc822 [transfert.eml]", "6 text/plain [notes.txt]",
	}
	if strings.Join(vu, "|") != strings.Join(attendu, "|") {
		t.Fatalf("feuilles :\n%s\nattendu :\n%s", strings.Join(vu, "\n"), strings.Join(attendu, "\n"))
	}
	if f[0].charset != "iso-8859-1" || f[0].encodage != "base64" || f[1].encodage != "quoted-printable" || f[2].dispo != "inline" || f[3].taille != 48000 {
		t.Fatalf("champs : %+v", f[:4])
	}
	// Le texte choisi est la version texte, pas le fichier notes.txt joint.
	c, ok := corps(f)
	if !ok || c.chemin != "1.1" {
		t.Fatalf("corps : %+v %v", c, ok)
	}
	var pj []string
	for _, p := range f {
		if p.estPieceJointe() {
			pj = append(pj, p.chemin)
		}
	}
	if strings.Join(pj, " ") != "3 4 5 6" {
		t.Fatalf("pieces jointes : %v (le logo integre n'en est pas une)", pj)
	}

	// Message d'une seule partie : la partie « 1 ».
	f = nil
	feuillesDe(structureDe(t, `("text" "html" ("charset" "utf-8") NIL NIL "7bit" 10 1 NIL NIL NIL)`), "", &f)
	if len(f) != 1 || f[0].chemin != "1" {
		t.Fatalf("une seule partie : %+v", f)
	}
	if c, ok := corps(f); !ok || c.sous != "html" {
		t.Fatalf("corps HTML : %+v %v", c, ok)
	}
	// Un fichier texte joint n'est jamais pris pour le corps du message, meme
	// place avant lui ; un message transfere sans disposition ni nom est une
	// piece jointe.
	f = nil
	feuillesDe(structureDe(t, `(("text" "plain" ("name" "notes.txt") NIL NIL "7bit" 20 1 NIL ("attachment" ("filename" "notes.txt")) NIL)`+
		`("text" "html" ("charset" "utf-8") NIL NIL "7bit" 10 1 NIL NIL NIL)`+
		`("message" "rfc822" NIL NIL NIL "7bit" 5000 ("Mon, 1 Jan 2024 10:00:00 +0000" "Sujet" NIL NIL NIL NIL NIL NIL NIL NIL) ("text" "plain" NIL NIL NIL "7bit" 10 1 NIL NIL NIL) 40 NIL NIL NIL)`+
		` "mixed" ("boundary" "b") NIL NIL)`), "", &f)
	if c, ok := corps(f); !ok || c.chemin != "2" || len(f) != 3 || !f[0].estPieceJointe() || !f[2].estPieceJointe() || f[1].estPieceJointe() {
		t.Fatalf("fichier texte joint et message transfere : corps %+v, feuilles %+v", c, f)
	}
	// Rien a montrer : une piece jointe seule, ou une structure vide.
	f = nil
	feuillesDe(structureDe(t, `("application" "pdf" ("name" "a.pdf") NIL NIL "base64" 10 NIL NIL NIL)`), "", &f)
	if _, ok := corps(f); ok || !f[0].estPieceJointe() {
		t.Fatalf("piece seule : %+v", f)
	}
	f = nil
	feuillesDe(noeud{genre: 'n'}, "", &f)
	feuillesDe(structureDe(t, `("text" "plain")`), "", &f)
	if len(f) != 0 {
		t.Fatalf("structures incompletes : %+v", f)
	}
}

func TestNomDeFichier(t *testing.T) {
	cas := []struct{ params, cle, attendu string }{
		{`("filename" "simple.pdf")`, "filename", "simple.pdf"},
		{`("NAME" "=?iso-8859-1?Q?R=E9sum=E9.doc?=")`, "name", "Résumé.doc"},
		{`("filename*" "utf-8'fr'%C3%89t%C3%A9%202024.zip")`, "filename", "Été 2024.zip"},
		{`("filename*1" "-suite.txt" "filename*0" "debut")`, "filename", "debut-suite.txt"},
		{`("filename*0*" "windows-1252''co%FBt%20" "filename*1*" "%E9lev%E9.pdf")`, "filename", "coût élevé.pdf"},
		{"(\"filename\" \"a\tb\r\nc.pdf\")", "filename", "a b  c.pdf"},
		{`("charset" "utf-8")`, "filename", ""},
		{`NIL`, "filename", ""},
	}
	for _, c := range cas {
		_, e := lire(t, "* 1 FETCH (X "+c.params+")\r\n")
		if nom := nomDeFichier(e[2].l[1], c.cle); nom != c.attendu {
			t.Errorf("%s : %q, attendu %q", c.params, nom, c.attendu)
		}
	}
}

func TestDecoderTransfert(t *testing.T) {
	texte := "Bonjour,\r\nVoici le relevé de l'été : 42 €.\r\n"
	b64 := base64.StdEncoding.EncodeToString([]byte(texte))
	plie := b64[:20] + "\r\n" + b64[20:40] + "\r\n" + b64[40:]
	if s := string(decoderTransfert([]byte(plie), "BASE64")); s != texte {
		t.Fatalf("base64 plie : %q", s)
	}
	// Contenu coupe au milieu d'un groupe de quatre : le debut est rendu.
	coupe := string(decoderTransfert([]byte(b64[:len(b64)-6]), "base64"))
	if coupe == "" || !strings.HasPrefix(texte, coupe) || len(coupe) < len(texte)-8 {
		t.Fatalf("base64 coupe : %q", coupe)
	}
	qp := "Voici le relev=C3=A9 de l'=C3=A9t=C3=A9, sur une ligne tr=C3=A8s longue qui est repli=\r\n=C3=A9e."
	if s := string(decoderTransfert([]byte(qp), "quoted-printable")); s != "Voici le relevé de l'été, sur une ligne très longue qui est repliée." {
		t.Fatalf("quoted-printable : %q", s)
	}
	if s := string(decoderTransfert([]byte("d=C3=A9but coup=C3"), "quoted-printable")); !strings.HasPrefix(s, "début coup") {
		t.Fatalf("quoted-printable coupe : %q", s)
	}
	for _, e := range []string{"7bit", "8bit", "binary", ""} {
		if s := string(decoderTransfert([]byte(texte), e)); s != texte {
			t.Fatalf("%s : %q", e, s)
		}
	}
}

func TestVersUTF8(t *testing.T) {
	latin, _ := charmap.ISO8859_1.NewEncoder().String("été à Zürich")
	win, _ := charmap.Windows1252.NewEncoder().String("coût : 12 €")
	cas := []struct{ octets, charset, attendu string }{
		{latin, "ISO-8859-1", "été à Zürich"},
		{win, "windows-1252", "coût : 12 €"},
		{win, "", "coût : 12 €"},               // sans jeu annonce : windows-1252
		{win, "x-inconnu", "coût : 12 €"},      // jeu inconnu : de meme
		{"déjà en UTF-8", "", "déjà en UTF-8"}, // UTF-8 valide laisse tel quel
		{"abc\xff", "utf-8", "abc\ufffd"},      // UTF-8 annonce mais abime
	}
	for _, c := range cas {
		if s := versUTF8([]byte(c.octets), c.charset); s != c.attendu || !utf8.ValidString(s) {
			t.Errorf("%q (%s) : %q, attendu %q", c.octets, c.charset, s, c.attendu)
		}
	}
}

// Du HTML il ne reste que le texte : ni script, ni style, ni adresse de lien,
// ni image.
func TestTexteDuHTML(t *testing.T) {
	source := `<html><head><title>Titre cache</title><style>p { color: red }</style></head>
<body><script>alert("x")</script>
<p>Bonjour&nbsp;Camille,</p>
<div>Votre commande n&deg;&nbsp;12 est   pr&ecirc;te
&agrave; partir.<br>Total&nbsp;: 42&nbsp;&euro;</div>
<p><a href="https://pistage.example/clic?id=123">Suivre le colis</a> <img src="https://pistage.example/pixel.gif" alt="pixel"></p>
<ul><li>Un</li><li>Deux</li></ul>
<svg><text>dessin</text></svg>
</body></html>`
	texte, tronque := nettoyerTexte(texteDuHTML(source), 1000)
	attendu := "Bonjour Camille,\n\nVotre commande n° 12 est prête à partir.\nTotal : 42 €\n\nSuivre le colis\n\nUn\nDeux"
	if texte != attendu || tronque {
		t.Fatalf("texte :\n%q\nattendu :\n%q", texte, attendu)
	}
	for _, interdit := range []string{"pistage", "alert", "color", "Titre", "dessin", "<", "pixel"} {
		if strings.Contains(texte, interdit) {
			t.Fatalf("%q dans le texte : %q", interdit, texte)
		}
	}
	// HTML coupe au milieu d'une balise ou d'un script : pas de panique, le
	// texte deja lu est rendu, la suite du script ne fuit pas.
	texte, _ = nettoyerTexte(texteDuHTML(`<p>Debut</p><script>var a = "<p>pas du texte</p>`), 1000)
	if texte != "Debut" {
		t.Fatalf("HTML coupe : %q", texte)
	}
	if texte, _ = nettoyerTexte(texteDuHTML(`<p>Debut</p><a href="http://x.exa`), 1000); texte != "Debut" {
		t.Fatalf("balise coupee : %q", texte)
	}
}

func TestNettoyerTexte(t *testing.T) {
	source := "\r\n\r\n  Ligne 1  \r\n\r\n\r\n\r\nLigne\u00a02\u200b\u200c\ufeff \t fin\r\n\u200b\r\n\r\nLigne 3\r\n\r\n"
	texte, tronque := nettoyerTexte(source, 1000)
	if texte != "Ligne 1\n\nLigne 2 fin\n\nLigne 3" || tronque {
		t.Fatalf("texte : %q", texte)
	}
	long := strings.Repeat("é", 50)
	texte, tronque = nettoyerTexte(long, 20)
	if utf8.RuneCountInString(texte) != 20 || !tronque || !utf8.ValidString(texte) {
		t.Fatalf("troncature : %q %v", texte, tronque)
	}
	if texte, tronque = nettoyerTexte(long, 50); texte != long || tronque {
		t.Fatalf("texte a la limite : %v", tronque)
	}
}

const brutMixte = "From: a@x.example\r\nSubject: Essai\r\nMIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=\"b1\"\r\n\r\n" +
	"preambule ignore\r\n--b1\r\n" +
	"Content-Type: multipart/alternative; boundary=b2\r\n\r\n" +
	"--b2\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n" +
	"Bonjour,\r\nvoici le relev=C3=A9.\r\n" +
	"--b2\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Version HTML</p>\r\n--b2--\r\n" +
	"--b1\r\nContent-Type: application/pdf; name=\"=?utf-8?Q?relev=C3=A9.pdf?=\"\r\nContent-Transfer-Encoding: base64\r\n" +
	"Content-Disposition: attachment; filename*=utf-8''relev%C3%A9.pdf\r\n\r\nJVBERi0xLjQK\r\n" +
	"--b1\r\nContent-Type: image/png\r\nContent-Disposition: inline\r\nContent-ID: <logo>\r\n\r\niVBORw0KGgo=\r\n" +
	"--b1--\r\n"

// Repli sans structure : le message brut est decoupe ici.
func TestAnalyserBrut(t *testing.T) {
	a := analyserBrut([]byte(brutMixte))
	if a.Texte != "Bonjour,\nvoici le relevé." || a.DepuisHTML || a.Tronque {
		t.Fatalf("texte : %+v", a)
	}
	if len(a.Pieces) != 1 || a.Pieces[0].Nom != "relevé.pdf" || a.Pieces[0].Type != "pdf" || a.Pieces[0].Taille == 0 {
		t.Fatalf("pieces : %+v", a.Pieces)
	}
	// Coupe au milieu de la piece jointe : le texte et la piece restent.
	coupe := brutMixte[:strings.Index(brutMixte, "JVBERi")+5]
	a = analyserBrut([]byte(coupe))
	if a.Texte != "Bonjour,\nvoici le relevé." || len(a.Pieces) != 1 {
		t.Fatalf("message coupe : %+v", a)
	}
	// Coupe avant la fin du texte.
	a = analyserBrut([]byte(brutMixte[:strings.Index(brutMixte, "voici")+5]))
	if a.Texte != "Bonjour,\nvoici" || len(a.Pieces) != 0 {
		t.Fatalf("texte coupe : %+v", a)
	}
	// HTML seul, en windows-1252, sans multipart.
	corpsHTML, _ := charmap.Windows1252.NewEncoder().String("<html><body><p>Coût : 5 €</p></body></html>")
	a = analyserBrut([]byte("Subject: x\r\nContent-Type: text/html; charset=windows-1252\r\n\r\n" + corpsHTML))
	if a.Texte != "Coût : 5 €" || !a.DepuisHTML {
		t.Fatalf("HTML seul : %+v", a)
	}
	// Sans Content-Type : du texte brut. Message illisible : apercu vide.
	if a = analyserBrut([]byte("Subject: x\r\n\r\nTexte nu\r\n")); a.Texte != "Texte nu" {
		t.Fatalf("sans type : %+v", a)
	}
	if a = analyserBrut([]byte("\x00\x01pas un message")); a.Texte != "" || a.Pieces == nil {
		t.Fatalf("illisible : %+v", a)
	}
	// Imbrication sans fin : bornee.
	var b strings.Builder
	b.WriteString("Content-Type: multipart/mixed; boundary=b0\r\n\r\n")
	for i := 0; i < 40; i++ {
		b.WriteString("--b" + string(rune('0'+i%10)) + "\r\nContent-Type: multipart/mixed; boundary=b" + string(rune('0'+(i+1)%10)) + "\r\n\r\n")
	}
	_ = analyserBrut([]byte(b.String()))
}
