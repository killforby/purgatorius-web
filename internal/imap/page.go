package imap

// Texte lisible d'une page web, pour montrer ce qu'un site a repondu sans
// l'afficher : memes regles que l'apercu des messages (texte seul, borne).

import (
	"strings"

	"golang.org/x/net/html"
)

// Parties d'une page qui ne disent rien de ce que le site repond : menus,
// bandeaux, pieds de page, listes deroulantes.
var balisesMuettesPage = map[string]bool{"nav": true, "header": true, "footer": true, "aside": true, "select": true, "menu": true}

// titreDuHTML rend le titre de la page (balise title), "" s'il n'y en a pas.
func titreDuHTML(source string) string {
	z := html.NewTokenizer(strings.NewReader(source))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken:
			if nom, _ := z.TagName(); string(nom) == "title" {
				if z.Next() == html.TextToken {
					return strings.Join(strings.Fields(string(z.Text())), " ")
				}
				return ""
			}
		}
	}
}

// sansParties retire d'un document HTML le contenu des balises donnees.
func sansParties(source string, muettes map[string]bool) string {
	z := html.NewTokenizer(strings.NewReader(source))
	var b strings.Builder
	muet := 0
	for {
		jeton := z.Next()
		if jeton == html.ErrorToken {
			return b.String()
		}
		brut := string(z.Raw())
		if jeton == html.StartTagToken || jeton == html.EndTagToken {
			if nom, _ := z.TagName(); muettes[string(nom)] {
				if jeton == html.StartTagToken {
					muet++
				} else if muet > 0 {
					muet--
				}
				continue
			}
		}
		if muet == 0 {
			b.WriteString(brut)
		}
	}
}

// TexteDePage rend le debut du texte lisible d'une page web : son titre,
// puis son texte sans menus ni pieds de page, borne a max caracteres. enHTML
// faux : le contenu est du texte brut. charset : le jeu de caracteres
// annonce par le site ("" : inconnu).
func TexteDePage(corps []byte, charset string, enHTML bool, max int) (texte string, tronque bool) {
	s := versUTF8(corps, charset)
	if !enHTML {
		return nettoyerTexte(s, max)
	}
	titre := titreDuHTML(s)
	texte = texteDuHTML(sansParties(s, balisesMuettesPage))
	if titre != "" && !strings.HasPrefix(strings.TrimSpace(texte), titre) {
		texte = titre + "\n\n" + texte
	}
	return nettoyerTexte(texte, max)
}
