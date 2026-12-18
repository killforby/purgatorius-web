// Package desinscription lit ce qu'une lettre d'information propose pour
// s'en desabonner (en-tetes List-Unsubscribe, RFC 2369, et
// List-Unsubscribe-Post, RFC 8058) et envoie la demande « en un clic ».
//
// La demande en un clic est une requete HTTPS POST vers une adresse que
// l'expediteur du message a choisie. Elle part de la machine de la personne :
// l'adresse est donc tenue pour hostile. Seul le HTTPS sur le port habituel
// est accepte, vers une adresse publique (jamais le reseau local ni la
// machine elle-meme, verifie au moment de la connexion), sans suivre de
// redirection, sans temoin ni identifiant, avec un delai court.
//
// Quand le message ne donne qu'un lien, Ouvrir le visite a la place de la
// personne, comme un navigateur sans memoire : un GET, avec les memes
// verifications a chaque etape, redirections comprises.
package desinscription

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// Methodes de desinscription, de la plus simple a la plus manuelle.
const (
	// Clic : l'application envoie elle-meme la demande (RFC 8058).
	Clic = "clic"
	// Lien : une page a ouvrir dans un navigateur.
	Lien = "lien"
	// Mail : un message a envoyer a une adresse.
	Mail = "mail"
	// Aucune : le message ne propose rien.
	Aucune = "aucune"
)

// Offre : ce qu'un message propose pour se desabonner.
type Offre struct {
	Methode string
	// URL : adresse de la demande (Clic) ou de la page (Lien).
	URL string
	// Hote : site de l'URL, a montrer avant d'agir.
	Hote string
	// Adresse : destinataire du message a envoyer (Mail).
	Adresse string
}

// longueurMax borne une adresse acceptee.
const longueurMax = 2048

// liens extrait les adresses entre chevrons d'un en-tete List-Unsubscribe
// (« <https://...>, <mailto:...> »). Les blancs que le repliage de l'en-tete
// a pu glisser dans une adresse sont retires.
func liens(entete string) []string {
	var out []string
	for {
		debut := strings.IndexByte(entete, '<')
		if debut < 0 {
			return out
		}
		fin := strings.IndexByte(entete[debut:], '>')
		if fin < 0 {
			return out
		}
		brut := entete[debut+1 : debut+fin]
		entete = entete[debut+fin+1:]
		lien := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
				return -1
			}
			return r
		}, brut)
		if lien != "" && len(lien) <= longueurMax {
			out = append(out, lien)
		}
	}
}

// adresseWeb valide une adresse http ou https et rend son site. https
// seulement si sur vaut vrai ; jamais d'identifiant dans l'adresse ; le site
// est un nom de domaine, jamais une adresse IP ni un nom local (une lettre
// d'information n'a aucune raison d'y renvoyer, un piege si).
func adresseWeb(lien string, sur bool) (hote string, ok bool) {
	u, err := url.Parse(lien)
	if err != nil || u.Host == "" || u.User != nil || u.Hostname() == "" {
		return "", false
	}
	if nom := u.Hostname(); !strings.Contains(strings.Trim(nom, "."), ".") || strings.Contains(nom, ":") || strings.HasSuffix(strings.ToLower(strings.TrimSuffix(nom, ".")), ".local") {
		return "", false
	} else if _, err := netip.ParseAddr(nom); err == nil {
		return "", false
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if sur {
			return "", false
		}
	default:
		return "", false
	}
	return strings.ToLower(u.Hostname()), true
}

// Lire choisit la methode d'apres les deux en-tetes du message : la demande
// en un clic si le message l'annonce et donne une adresse https, sinon un
// lien, sinon une adresse a laquelle ecrire.
func Lire(listUnsubscribe, listUnsubscribePost string) Offre {
	tous := liens(listUnsubscribe)
	unClic := strings.EqualFold(strings.Join(strings.Fields(listUnsubscribePost), ""), "List-Unsubscribe=One-Click")
	if unClic {
		for _, l := range tous {
			if hote, ok := adresseWeb(l, true); ok && portHabituel(l) {
				return Offre{Methode: Clic, URL: l, Hote: hote}
			}
		}
	}
	// Un lien https de preference, sinon http.
	for _, sur := range []bool{true, false} {
		for _, l := range tous {
			if hote, ok := adresseWeb(l, sur); ok {
				return Offre{Methode: Lien, URL: l, Hote: hote}
			}
		}
	}
	for _, l := range tous {
		if len(l) > 7 && strings.EqualFold(l[:7], "mailto:") {
			adresse, _, _ := strings.Cut(l[7:], "?")
			if a, err := url.PathUnescape(adresse); err == nil {
				adresse = a
			}
			if a, err := mail.ParseAddress(adresse); err == nil && a.Name == "" {
				return Offre{Methode: Mail, Adresse: a.Address}
			}
		}
	}
	return Offre{Methode: Aucune}
}

// portHabituel : l'adresse ne designe pas d'autre port que celui du HTTPS.
func portHabituel(lien string) bool {
	u, err := url.Parse(lien)
	return err == nil && (u.Port() == "" || u.Port() == "443")
}

// Erreurs de Demander.
var (
	// ErrAdresse : l'adresse n'est pas une adresse https publique acceptable.
	ErrAdresse = errors.New("adresse de desinscription refusee")
	// ErrRedirection : le site renvoie vers une autre page au lieu de
	// repondre ; la desinscription n'est pas confirmee.
	ErrRedirection = errors.New("le site renvoie vers une autre page")
)

// ErrRefus : le site a repondu par une erreur.
type ErrRefus struct{ Statut int }

func (e *ErrRefus) Error() string { return fmt.Sprintf("le site a repondu %d", e.Statut) }

// reseauxInterdits : plages qui ne sont pas l'Internet public, en plus de
// celles que netip sait reconnaitre (boucle locale, reseaux prives, lien
// local, multidiffusion, adresse indefinie).
var reseauxInterdits = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // « ce reseau »
	netip.MustParsePrefix("100.64.0.0/10"),   // partage d'adresses des operateurs
	netip.MustParsePrefix("192.0.0.0/24"),    // protocoles IETF
	netip.MustParsePrefix("192.0.2.0/24"),    // documentation
	netip.MustParsePrefix("198.18.0.0/15"),   // bancs d'essai
	netip.MustParsePrefix("198.51.100.0/24"), // documentation
	netip.MustParsePrefix("203.0.113.0/24"),  // documentation
	netip.MustParsePrefix("240.0.0.0/4"),     // reserve
	netip.MustParsePrefix("64:ff9b::/96"),    // traduction vers IPv4
	netip.MustParsePrefix("2001:db8::/32"),   // documentation
}

// Publique : l'adresse IP est sur l'Internet public.
func Publique(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, r := range reseauxInterdits {
		if r.Contains(ip) {
			return false
		}
	}
	return true
}

// controle refuse, au moment ou la connexion s'ouvre, toute adresse qui
// n'est pas publique ou tout port autre que 443 : c'est l'adresse reellement
// jointe qui est verifiee, pas ce que le nom annoncait. Variable pour les
// tests (faux site sur la boucle locale).
var controle = func(reseau, adresse string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(adresse)
	if err != nil || ap.Port() != 443 || !Publique(ap.Addr()) {
		return ErrAdresse
	}
	return nil
}

// configTLS : nil en production (reglages par defaut) ; les tests y mettent
// l'autorite de leur faux site.
var configTLS *tls.Config

// delai borne une demande, de la connexion a la reponse.
const delai = 20 * time.Second

// Demander envoie la demande de desinscription en un clic (RFC 8058) : un
// POST vers lien, de corps « List-Unsubscribe=One-Click ». nil : le site a
// accepte la demande (reponse 2xx).
func Demander(ctx context.Context, lien string) error {
	if _, ok := adresseWeb(lien, true); !ok || !portHabituel(lien) || len(lien) > longueurMax {
		return ErrAdresse
	}
	return envoyer(ctx, lien)
}

// transportSur : connexions directes dont chaque adresse jointe passe par
// controle. Sans connexion gardee ouverte : chaque requete (chaque etape d'une
// redirection) ouvre la sienne, donc est controlee.
func transportSur() *http.Transport {
	return &http.Transport{
		Proxy: nil, // connexion directe : c'est elle que controle verifie
		DialContext: (&net.Dialer{
			Timeout: 10 * time.Second,
			Control: func(reseau, adresse string, c syscall.RawConn) error { return controle(reseau, adresse, c) },
		}).DialContext,
		TLSClientConfig:        configTLS,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  15 * time.Second,
		DisableKeepAlives:      true,
		MaxResponseHeaderBytes: 64 << 10,
	}
}

// envoyer fait la requete ; l'adresse a deja ete validee par Demander (les
// tests l'appellent directement pour joindre leur faux site, dont le port
// n'est pas 443).
func envoyer(ctx context.Context, lien string) error {
	transport := transportSur()
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		Timeout:   delai,
		// Aucune redirection n'est suivie : elle menerait ailleurs que la ou
		// la personne a accepte d'ecrire.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, lien, strings.NewReader("List-Unsubscribe=One-Click"))
	if err != nil {
		return ErrAdresse
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Purgatorius")
	rep, err := client.Do(req)
	if err != nil {
		if errors.Is(err, ErrAdresse) {
			return ErrAdresse
		}
		return err
	}
	defer rep.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(rep.Body, 64<<10))
	switch {
	case rep.StatusCode >= 200 && rep.StatusCode < 300:
		return nil
	case rep.StatusCode >= 300 && rep.StatusCode < 400:
		return ErrRedirection
	}
	return &ErrRefus{Statut: rep.StatusCode}
}

// Page : ce qu'un site a repondu a l'ouverture d'un lien de desinscription.
type Page struct {
	// Hote : site qui a repondu, apres les redirections eventuelles.
	Hote string
	// Type : type de contenu annonce (en-tete Content-Type, tel quel).
	Type string
	// Corps : debut de la reponse, LimitePage octets au plus.
	Corps []byte
	// Tronque : la reponse etait plus longue.
	Tronque bool
}

const (
	// LimitePage borne ce qui est lu d'une page.
	LimitePage = 256 << 10
	// redirectionsMax borne les redirections suivies par Ouvrir.
	redirectionsMax = 5
)

// Ouvrable : le lien peut etre visite par Ouvrir. Memes exigences que pour
// une demande en un clic : https, port habituel, nom de domaine.
func Ouvrable(lien string) bool {
	_, ok := adresseWeb(lien, true)
	return ok && portHabituel(lien) && len(lien) <= longueurMax
}

// etapeAcceptable : l'adresse vers laquelle une redirection renvoie peut etre
// suivie. Variable pour les tests (faux site sur la boucle locale).
var etapeAcceptable = func(u *url.URL) bool { return Ouvrable(u.String()) }

// Ouvrir visite le lien de desinscription a la place de la personne, comme
// un navigateur sans memoire : un GET, sans temoin ni identifiant ni page
// d'origine. Les redirections sont suivies (redirectionsMax au plus), chacune
// soumise aux memes exigences que l'adresse de depart. La page rendue est
// celle qu'a servie le site (reponse 2xx) : c'est a la personne de lire si la
// desinscription est faite.
func Ouvrir(ctx context.Context, lien string) (Page, error) {
	if !Ouvrable(lien) {
		return Page{}, ErrAdresse
	}
	return visiter(ctx, lien)
}

// visiter fait la requete ; l'adresse de depart a deja ete validee par Ouvrir
// (les tests l'appellent directement pour joindre leur faux site).
func visiter(ctx context.Context, lien string) (Page, error) {
	transport := transportSur()
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		Timeout:   delai,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > redirectionsMax || !etapeAcceptable(req.URL) {
				return ErrRedirection
			}
			// Pas de page d'origine : l'adresse precedente porte le jeton de
			// desinscription.
			req.Header.Del("Referer")
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, lien, nil)
	if err != nil {
		return Page{}, ErrAdresse
	}
	req.Header.Set("User-Agent", "Purgatorius")
	req.Header.Set("Accept", "text/html, text/plain;q=0.9, */*;q=0.1")
	rep, err := client.Do(req)
	if err != nil {
		switch {
		case errors.Is(err, ErrAdresse):
			return Page{}, ErrAdresse
		case errors.Is(err, ErrRedirection):
			return Page{}, ErrRedirection
		}
		return Page{}, err
	}
	defer rep.Body.Close()
	switch {
	case rep.StatusCode >= 300 && rep.StatusCode < 400:
		return Page{}, ErrRedirection // redirection sans adresse a suivre
	case rep.StatusCode < 200 || rep.StatusCode >= 400:
		return Page{}, &ErrRefus{Statut: rep.StatusCode}
	}
	corps, err := io.ReadAll(io.LimitReader(rep.Body, LimitePage+1))
	if err != nil && len(corps) == 0 {
		return Page{}, err
	}
	p := Page{Hote: strings.ToLower(rep.Request.URL.Hostname()), Type: rep.Header.Get("Content-Type"), Corps: corps}
	if len(corps) > LimitePage {
		p.Corps, p.Tronque = corps[:LimitePage], true
	}
	return p, nil
}
