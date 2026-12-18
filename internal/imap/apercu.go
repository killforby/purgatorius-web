package imap

// Apercu d'un message : son texte et la liste de ses pieces jointes, lus a la
// demande dans le dossier ouvert. Rien n'est mis en cache, aucune piece
// jointe n'est telechargee, et la lecture ne change rien dans la boite
// (BODY.PEEK ne marque pas le message comme lu).
//
// Le texte vient de la premiere partie text/plain du message, sinon de sa
// premiere partie text/html dont les balises sont retirees : ni image, ni
// lien, ni mise en forme, donc rien qui puisse appeler l'exterieur.

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// ErrMessageAbsent : le message n'est plus dans le dossier ouvert.
var ErrMessageAbsent = errors.New("message absent du dossier")

// Bornes de l'apercu.
const (
	// LimiteApercu : octets lus au plus dans la partie texte (encodee).
	LimiteApercu = 256 << 10
	// caracteresApercu : longueur du texte rendu, au plus.
	caracteresApercu = 20000
)

// PieceJointe : une piece jointe telle que le serveur la decrit.
type PieceJointe struct {
	Nom    string `json:"nom"`    // "" : sans nom
	Type   string `json:"type"`   // categorie (pdf, image, archive...), voir Categorie
	Taille int64  `json:"taille"` // taille du fichier, estimee (voir tailleFichier)
	// Integree : image placee dans le corps du message (logo, signature,
	// photo collee dans le texte) plutot que jointe a part.
	Integree bool `json:"integree"`
}

// tailleFichier estime la taille du fichier joint a partir de la place qu'il
// occupe dans le message. Une piece jointe voyage presque toujours en base64
// (57 octets par ligne de 76 caracteres et son retour a la ligne) : le
// fichier pese environ 27 % de moins que ce que le serveur annonce.
func tailleFichier(encodage string, taille int64) int64 {
	if strings.EqualFold(encodage, "base64") {
		return taille * 57 / 78
	}
	return taille
}

// Apercu : ce qui est montre d'un message.
type Apercu struct {
	Texte string
	// Tronque : le texte est plus long que ce qui est rendu.
	Tronque bool
	// DepuisHTML : le message n'a pas de version texte, Texte est tire de sa
	// version HTML.
	DepuisHTML bool
	Pieces     []PieceJointe
	// Incomplet : le serveur n'a pas su decrire le message et seul son debut
	// a ete lu ; des pieces jointes peuvent manquer a la liste.
	Incomplet bool
}

// partieMIME : une feuille de la structure du message.
type partieMIME struct {
	chemin   string // numero de partie IMAP ("1", "2.1")
	typ      string
	sous     string
	charset  string
	encodage string
	taille   int64
	dispo    string
	nom      string
}

// feuillesDe parcourt un BODYSTRUCTURE et numerote ses feuilles comme IMAP
// (RFC 3501, 6.4.5) : un message d'une seule partie a la partie « 1 » ; les
// sous-parties d'un multipart sont 1, 2... sous le numero du multipart. Une
// partie message/rfc822 est une feuille (un message joint), on n'y entre pas.
func feuillesDe(n noeud, chemin string, out *[]partieMIME) {
	if len(n.l) == 0 {
		return
	}
	if n.l[0].genre == 'l' {
		for i, x := range n.l {
			if x.genre != 'l' {
				break
			}
			sous := strconv.Itoa(i + 1)
			if chemin != "" {
				sous = chemin + "." + sous
			}
			feuillesDe(x, sous, out)
		}
		return
	}
	if len(n.l) < 7 {
		return
	}
	if chemin == "" {
		chemin = "1"
	}
	p := partieMIME{chemin: chemin, typ: chaine(n.l[0]), sous: chaine(n.l[1]), encodage: chaine(n.l[5])}
	p.taille, _ = strconv.ParseInt(n.l[6].s, 10, 64)
	p.charset = param(n.l[2], "charset")
	idxDispo := 8 // md5 en 7, disposition en 8
	switch {
	case p.typ == "text":
		idxDispo = 9 // + nombre de lignes
	case p.typ == "message" && p.sous == "rfc822":
		idxDispo = 11 // + enveloppe, corps, lignes
	}
	if idxDispo < len(n.l) && n.l[idxDispo].genre == 'l' && len(n.l[idxDispo].l) >= 1 {
		p.dispo = chaine(n.l[idxDispo].l[0])
		if len(n.l[idxDispo].l) >= 2 {
			p.nom = nomDeFichier(n.l[idxDispo].l[1], "filename")
		}
	}
	if p.nom == "" {
		p.nom = nomDeFichier(n.l[2], "name")
	}
	*out = append(*out, p)
}

// nomDeFichier lit un nom dans une liste de parametres MIME : la forme simple
// (cle), avec mots encodes RFC 2047 que beaucoup de clients y mettent, et les
// formes RFC 2231 (cle*, cle*0, cle*1*...) qui portent un jeu de caracteres
// et decoupent les noms longs.
func nomDeFichier(params noeud, cle string) string {
	if v := param(params, cle); v != "" {
		if s, err := (&mime.WordDecoder{CharsetReader: lecteurCharset}).DecodeHeader(v); err == nil {
			v = s
		}
		return nettoyerNom(v)
	}
	type morceau struct {
		rang   int
		valeur string
		encode bool
	}
	var morceaux []morceau
	for i := 0; i+1 < len(params.l); i += 2 {
		k := strings.ToLower(params.l[i].s)
		if !strings.HasPrefix(k, cle+"*") {
			continue
		}
		reste := strings.TrimPrefix(k, cle+"*")
		m := morceau{valeur: params.l[i+1].s}
		if strings.HasSuffix(reste, "*") {
			m.encode = true
			reste = strings.TrimSuffix(reste, "*")
		}
		if reste == "" {
			m.encode = true // cle* : une seule valeur, encodee
		} else if m.rang, _ = strconv.Atoi(reste); m.rang < 0 {
			continue
		}
		morceaux = append(morceaux, m)
	}
	if len(morceaux) == 0 {
		return ""
	}
	sort.SliceStable(morceaux, func(i, j int) bool { return morceaux[i].rang < morceaux[j].rang })
	charset := ""
	var b strings.Builder
	for i, m := range morceaux {
		v := m.valeur
		if m.encode {
			if i == 0 {
				// charset'langue'valeur
				if x := strings.SplitN(v, "'", 3); len(x) == 3 {
					charset, v = x[0], x[2]
				}
			}
			if s, err := url.PathUnescape(v); err == nil {
				v = s
			}
		}
		b.WriteString(v)
	}
	return nettoyerNom(versUTF8([]byte(b.String()), charset))
}

// nettoyerNom : un nom de fichier sur une ligne, sans caractere de controle.
func nettoyerNom(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// versUTF8 convertit des octets du jeu de caracteres annonce. Sans jeu
// annonce (ou inconnu), des octets qui ne sont pas de l'UTF-8 valide sont lus
// comme du windows-1252, le cas courant des vieux messages.
func versUTF8(donnees []byte, charset string) string {
	if charset != "" {
		if r, err := lecteurCharset(charset, bytes.NewReader(donnees)); err == nil {
			if b, err := io.ReadAll(r); err == nil {
				return strings.ToValidUTF8(string(b), "\ufffd")
			}
		}
	}
	if !utf8.Valid(donnees) {
		if r, err := lecteurCharset("windows-1252", bytes.NewReader(donnees)); err == nil {
			if b, err := io.ReadAll(r); err == nil {
				return string(b)
			}
		}
	}
	return strings.ToValidUTF8(string(donnees), "\ufffd")
}

// estPieceJointe : meme regle que parties (message.go) pour les pieces
// jointes : un message joint, une partie declaree jointe, ou une partie non
// textuelle qui porte un nom de fichier. Les images integrees sans nom (logo,
// signature) n'en sont pas.
func (p partieMIME) estPieceJointe() bool {
	switch {
	case p.typ == "message" && p.sous == "rfc822", p.dispo == "attachment":
		return true
	case p.typ == "text" || p.typ == "multipart":
		return false
	}
	return p.nom != ""
}

// piece decrit la partie comme piece jointe ; taille : la place qu'elle
// occupe dans le message.
func (p partieMIME) piece(taille int64) PieceJointe {
	return PieceJointe{Nom: p.nom, Type: Categorie(p.typ, p.sous, p.nom), Taille: tailleFichier(p.encodage, taille),
		Integree: p.typ == "image" && p.dispo == "inline"}
}

// corps choisit la partie a montrer : la premiere text/plain qui n'est pas
// une piece jointe, sinon la premiere text/html.
func corps(feuilles []partieMIME) (partieMIME, bool) {
	for _, sous := range []string{"plain", "html"} {
		for _, p := range feuilles {
			if p.typ == "text" && p.sous == sous && !p.estPieceJointe() {
				return p, true
			}
		}
	}
	return partieMIME{}, false
}

// decoderTransfert defait l'encodage de transfert. Le contenu peut etre
// coupe (lecture partielle) : ce qui se decode est garde.
func decoderTransfert(brut []byte, encodage string) []byte {
	switch strings.ToLower(encodage) {
	case "base64":
		propre := bytes.Map(func(r rune) rune {
			switch {
			case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '+', r == '/':
				return r
			}
			return -1
		}, brut)
		if len(propre)%4 == 1 { // contenu coupe : un caractere isole ne code rien
			propre = propre[:len(propre)-1]
		}
		out := make([]byte, base64.RawStdEncoding.DecodedLen(len(propre)))
		n, _ := base64.RawStdEncoding.Decode(out, propre)
		return out[:n]
	case "quoted-printable":
		out, _ := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(brut)))
		return out
	}
	return brut
}

// Balises HTML dont le contenu n'est pas du texte a lire, balises qui
// separent des paragraphes (ligne vide) et balises qui changent de ligne.
var (
	balisesMuettes = map[string]bool{"script": true, "style": true, "head": true, "title": true, "template": true, "noscript": true, "svg": true}
	balisesDeBloc  = map[string]bool{"p": true, "table": true, "blockquote": true, "hr": true, "ul": true, "ol": true, "pre": true,
		"section": true, "article": true, "header": true, "footer": true,
		"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true}
	balisesDeLigne = map[string]bool{"div": true, "tr": true, "li": true}
)

// texteDuHTML retire les balises d'un document HTML : il ne reste que le
// texte, une ligne par bloc. Les liens perdent leur adresse, les images
// disparaissent.
func texteDuHTML(source string) string {
	z := html.NewTokenizer(strings.NewReader(source))
	var b strings.Builder
	muet := 0              // profondeur dans une balise muette
	sauts := 2             // retours a la ligne en fin de texte (debut : rien a separer)
	espace := false        // un blanc separe le texte deja ecrit de la suite
	finir := func(n int) { // le texte se termine par au moins n retours
		for ; sauts < n; sauts++ {
			b.WriteByte('\n')
		}
		espace = false
	}
	for {
		switch jeton := z.Next(); jeton {
		case html.ErrorToken:
			return b.String()
		case html.TextToken:
			if muet > 0 {
				continue
			}
			// En HTML, les blancs (retours a la ligne compris) ne valent
			// qu'une espace, et seulement la ou la source en met : « <b>mot</b>. »
			// reste « mot. ».
			brut := string(z.Text())
			mots := strings.Fields(brut)
			if len(mots) == 0 {
				espace = espace || brut != ""
				continue
			}
			if sauts == 0 && (espace || blancHTML(brut[0])) {
				b.WriteByte(' ')
			}
			b.WriteString(strings.Join(mots, " "))
			espace = blancHTML(brut[len(brut)-1])
			sauts = 0
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			nom, _ := z.TagName()
			balise := string(nom)
			switch {
			case balisesMuettes[balise]:
				if jeton == html.StartTagToken {
					muet++
				} else if jeton == html.EndTagToken && muet > 0 {
					muet--
				}
			case muet > 0:
			case balise == "br":
				b.WriteByte('\n')
				sauts++
				espace = false
			case balisesDeBloc[balise]:
				finir(2)
			case balisesDeLigne[balise]:
				finir(1)
			}
		}
	}
}

// blancHTML : l'octet est un blanc au sens du HTML.
func blancHTML(c byte) bool { return c == ' ' || c == '\n' || c == '\t' || c == '\r' || c == '\f' }

// Caracteres invisibles dont les lettres d'information remplissent leur
// texte d'accroche.
var invisibles = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200d", "", "\u2060", "", "\ufeff", "", "\u034f", "", "\u00ad", "", "\u00a0", " ", "\r\n", "\n", "\r", "\n")

// nettoyerTexte : lignes sans blancs de fin, pas plus d'une ligne vide de
// suite, texte borne a max caracteres.
func nettoyerTexte(s string, max int) (string, bool) {
	lignes := strings.Split(invisibles.Replace(s), "\n")
	var out []string
	vides := 0
	for _, l := range lignes {
		l = strings.TrimRight(strings.Join(strings.Fields(l), " "), " ")
		if l == "" {
			if vides++; vides > 1 || len(out) == 0 {
				continue
			}
		} else {
			vides = 0
		}
		out = append(out, l)
	}
	s = strings.TrimSpace(strings.Join(out, "\n"))
	if utf8.RuneCountInString(s) <= max {
		return s, false
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:max])), true
}

// paires rend les couples cle / valeur d'un FETCH s'il concerne le message
// uid (un serveur peut glisser le FETCH d'un autre message dans la reponse).
func pairesDuMessage(e []noeud, uid uint32) (map[string]noeud, bool) {
	if len(e) < 3 || !strings.EqualFold(e[1].s, "FETCH") || e[2].genre != 'l' {
		return nil, false
	}
	m := map[string]noeud{}
	for i := 0; i+1 < len(e[2].l); i += 2 {
		m[strings.ToUpper(e[2].l[i].s)] = e[2].l[i+1]
	}
	if u, ok := m["UID"]; !ok || u.s != strconv.FormatUint(uint64(uid), 10) {
		return nil, false
	}
	return m, true
}

// Apercu lit le texte et les pieces jointes du message uid dans le dossier
// ouvert (Examiner). ErrMessageAbsent si le message n'y est plus.
func (c *Client) Apercu(uid uint32) (Apercu, error) {
	var structure noeud
	trouve := false
	if _, err := c.commande(fmt.Sprintf("UID FETCH %d (UID BODYSTRUCTURE)", uid), func(e []noeud) {
		if m, ok := pairesDuMessage(e, uid); ok {
			if s, ok := m["BODYSTRUCTURE"]; ok {
				structure, trouve = s, true
			}
		}
	}); err != nil {
		// Exchange ne sait pas calculer la structure de certains messages
		// (NO) : on lit alors le debut du message brut.
		var es *ErreurServeur
		if errors.As(err, &es) && es.Statut == "NO" {
			return c.apercuBrut(uid)
		}
		return Apercu{}, err
	}
	if !trouve {
		return Apercu{}, ErrMessageAbsent
	}
	var feuilles []partieMIME
	feuillesDe(structure, "", &feuilles)
	a := Apercu{Pieces: []PieceJointe{}}
	for _, p := range feuilles {
		if p.estPieceJointe() {
			a.Pieces = append(a.Pieces, p.piece(p.taille))
		}
	}
	texte, ok := corps(feuilles)
	if !ok {
		return a, nil
	}
	brut, _, err := c.debut(uid, texte.chemin)
	if err != nil {
		return Apercu{}, err
	}
	a.rendre(decoderTransfert([]byte(brut), texte.encodage), texte.charset, texte.sous == "html")
	if texte.taille > LimiteApercu {
		a.Tronque = true
	}
	return a, nil
}

// rendre met en forme le texte de l'apercu a partir du contenu decode.
func (a *Apercu) rendre(contenu []byte, charset string, enHTML bool) {
	s := versUTF8(contenu, charset)
	if enHTML {
		s = texteDuHTML(s)
		a.DepuisHTML = true
	}
	a.Texte, a.Tronque = nettoyerTexte(s, caracteresApercu)
}

// debut lit les premiers octets d'une section du message (BODY.PEEK : le
// message n'est pas marque comme lu). present : le serveur connait le message.
func (c *Client) debut(uid uint32, section string) (brut string, present bool, err error) {
	_, err = c.commande(fmt.Sprintf("UID FETCH %d (UID BODY.PEEK[%s]<0.%d>)", uid, section, LimiteApercu), func(e []noeud) {
		if m, ok := pairesDuMessage(e, uid); ok {
			present = true
			for k, v := range m {
				if strings.HasPrefix(k, "BODY[") && v.genre == 's' {
					brut = v.s
				}
			}
		}
	})
	return brut, present, err
}

// apercuBrut : repli quand le serveur refuse de decrire le message. Le debut
// du message brut est lu et decoupe ici ; au-dela, texte et pieces jointes
// restent inconnus (Incomplet).
func (c *Client) apercuBrut(uid uint32) (Apercu, error) {
	brut, present, err := c.debut(uid, "")
	if err != nil {
		return Apercu{}, err
	}
	if !present {
		return Apercu{}, ErrMessageAbsent
	}
	a := analyserBrut([]byte(brut))
	if len(brut) >= LimiteApercu {
		a.Incomplet = true
	}
	return a, nil
}

// profondeurMIME borne l'imbrication des parties d'un message brut.
const profondeurMIME = 8

// analyserBrut decoupe un message brut, eventuellement coupe : la premiere
// partie texte (text/plain, sinon text/html) et les pieces jointes visibles.
func analyserBrut(brut []byte) Apercu {
	a := Apercu{Pieces: []PieceJointe{}}
	m, err := mail.ReadMessage(bytes.NewReader(brut))
	if err != nil {
		return a
	}
	var texte, enHTML *partieBrute
	explorerBrut(textproto.MIMEHeader(m.Header), m.Body, 0, func(p partieBrute) {
		switch {
		case p.estPieceJointe():
			a.Pieces = append(a.Pieces, p.piece(int64(len(p.contenu))))
		case p.typ == "text" && p.sous == "plain" && texte == nil:
			texte = &p
		case p.typ == "text" && p.sous == "html" && enHTML == nil:
			enHTML = &p
		}
	})
	switch {
	case texte != nil:
		a.rendre(decoderTransfert(texte.contenu, texte.encodage), texte.charset, false)
	case enHTML != nil:
		a.rendre(decoderTransfert(enHTML.contenu, enHTML.encodage), enHTML.charset, true)
	}
	return a
}

// partieBrute : une feuille lue dans le message brut.
type partieBrute struct {
	partieMIME
	contenu []byte
}

func explorerBrut(entetes textproto.MIMEHeader, corps io.Reader, prof int, feuille func(partieBrute)) {
	typ, params, err := mime.ParseMediaType(entetes.Get("Content-Type"))
	if err != nil || typ == "" {
		typ, params = "text/plain", map[string]string{}
	}
	if strings.HasPrefix(typ, "multipart/") && params["boundary"] != "" && prof < profondeurMIME {
		mr := multipart.NewReader(corps, params["boundary"])
		for {
			p, err := mr.NextRawPart()
			if err != nil {
				return // fin, ou message coupe
			}
			explorerBrut(p.Header, p, prof+1, feuille)
		}
	}
	p := partieBrute{}
	p.typ, p.sous, _ = strings.Cut(typ, "/")
	p.charset = params["charset"]
	p.encodage = strings.ToLower(strings.TrimSpace(entetes.Get("Content-Transfer-Encoding")))
	dec := &mime.WordDecoder{CharsetReader: lecteurCharset}
	nom := func(v string) string {
		if s, err := dec.DecodeHeader(v); err == nil {
			v = s
		}
		return nettoyerNom(v)
	}
	if d, dp, err := mime.ParseMediaType(entetes.Get("Content-Disposition")); err == nil {
		p.dispo, p.nom = d, nom(dp["filename"])
	}
	if p.nom == "" {
		p.nom = nom(params["name"])
	}
	p.contenu, _ = io.ReadAll(corps) // un message coupe rend ce qui a ete lu
	feuille(p)
}
