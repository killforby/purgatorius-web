package imap

import (
	"strings"
	"testing"
)

func TestTexteDePage(t *testing.T) {
	page := `<!doctype html><html><head><title>  D&eacute;sinscription
 confirm&eacute;e </title><style>body{color:red}</style><script>alert("x")</script></head>
<body><header><a href="/">Accueil</a> <a href="/films">Films</a></header>
<nav><ul><li>Menu 1</li><li>Menu 2</li></ul></nav>
<h1>C'est not&eacute;</h1><p>Vous ne recevrez plus la lettre <b>hebdomadaire</b>.</p>
<form><select><option>Raison 1</option></select><button>Me r&eacute;abonner</button></form>
<noscript><img src="https://pisteur.example/p.gif"></noscript>
<aside>Publicit&eacute;</aside><footer>Mentions l&eacute;gales</footer></body></html>`
	texte, tronque := TexteDePage([]byte(page), "utf-8", true, 600)
	want := "Désinscription confirmée\n\nC'est noté\n\nVous ne recevrez plus la lettre hebdomadaire.\n\nMe réabonner"
	if texte != want || tronque {
		t.Fatalf("texte de la page :\n%q\nattendu :\n%q (tronque %v)", texte, want, tronque)
	}
	// Rien de ce qui n'est pas du texte lisible ne passe.
	for _, interdit := range []string{"Accueil", "Menu", "Raison", "Publicit", "Mentions", "alert", "color", "pisteur", "<", ">"} {
		if strings.Contains(texte, interdit) {
			t.Errorf("le texte contient %q : %q", interdit, texte)
		}
	}
	// Le titre n'est pas repete quand la page commence par lui.
	if texte, _ = TexteDePage([]byte(`<title>Au revoir</title><body><h1>Au revoir</h1><p>A bientot.</p>`), "", true, 600); texte != "Au revoir\n\nA bientot." {
		t.Fatalf("titre repete : %q", texte)
	}
	// Borne.
	if texte, tronque = TexteDePage([]byte("<p>"+strings.Repeat("mot ", 500)+"</p>"), "", true, 40); len([]rune(texte)) > 40 || !tronque {
		t.Fatalf("borne : %d caracteres, tronque %v", len([]rune(texte)), tronque)
	}
	// Page sans texte (application qui ne s'affiche qu'avec JavaScript).
	if texte, tronque = TexteDePage([]byte(`<html><head><script src="/app.js"></script></head><body><div id="root"></div><noscript>Activez JavaScript</noscript></body></html>`), "", true, 600); texte != "" || tronque {
		t.Fatalf("page sans texte : %q", texte)
	}
	// Texte brut, jeu de caracteres annonce.
	if texte, _ = TexteDePage([]byte("D\xe9sinscription faite\r\n\r\n\r\n\r\nMerci   "), "iso-8859-1", false, 600); texte != "Désinscription faite\n\nMerci" {
		t.Fatalf("texte brut : %q", texte)
	}
	// Le jeu de caracteres annonce compte : cet octet est le symbole de
	// l'euro en ISO-8859-15, pas ailleurs.
	if texte, _ = TexteDePage([]byte("Prix : 5 \xa4"), "iso-8859-15", false, 600); texte != "Prix : 5 €" {
		t.Fatalf("jeu de caracteres annonce : %q", texte)
	}
	if texte, _ = TexteDePage([]byte("<p>Prix : 5 \xa4</p>"), "iso-8859-15", true, 600); texte != "Prix : 5 €" {
		t.Fatalf("jeu de caracteres annonce, page HTML : %q", texte)
	}
	// Texte brut : les chevrons restent du texte.
	if texte, _ = TexteDePage([]byte("a <b> c"), "", false, 600); texte != "a <b> c" {
		t.Fatalf("texte brut avec chevrons : %q", texte)
	}
	// Les blancs entre balises de texte : la ou la source en met, pas ailleurs.
	for source, want := range map[string]string{
		`<p><a>un</a> <a>deux</a></p>`:             "un deux",
		`<p><span>col</span><span>le</span></p>`:   "colle",
		"<p><b>gras</b>\n<i>italique</i>, fin</p>": "gras italique, fin",
		`<p>mot <b>gras</b> suite</p>`:             "mot gras suite",
		`<p>ligne<br> suite</p><p> autre </p>`:     "ligne\nsuite\n\nautre",
	} {
		if texte, _ = TexteDePage([]byte(source), "", true, 600); texte != want {
			t.Errorf("%s : %q, attendu %q", source, texte, want)
		}
	}
	// Balises jamais fermees : pas de texte perdu au-dela du raisonnable, pas d'erreur.
	if texte, _ = TexteDePage([]byte(`<nav><p>menu<p>encore`), "", true, 600); texte != "" {
		t.Fatalf("menu jamais ferme : %q", texte)
	}
}
