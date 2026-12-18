// Package signalspam signale un message a Signal Spam (signal-spam.fr), la
// plateforme francaise de signalement des courriers indesirables et
// frauduleux, par l'interface qu'emploient ses propres modules de messagerie.
//
// Le message part en entier, en-tetes compris (c'est ce que le service
// analyse), avec l'identifiant et le mot de passe du compte Signal Spam de la
// personne. Tout part vers une seule adresse, fixe, en HTTPS, certificat
// verifie. Une redirection n'est jamais suivie : elle emporterait le mot de
// passe et le message ailleurs. Ni le mot de passe ni le message
// n'apparaissent dans une erreur.
package signalspam

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// Adresse du service. Elle n'est pas reglable : un reglage permettrait
	// d'envoyer le mot de passe et les messages a un autre serveur.
	Adresse = "https://www.signal-spam.fr/api/signaler"
	// TailleMax : taille acceptee d'un message a signaler, en octets.
	TailleMax = 20 << 20
)

// Dossier d'origine du message, tel que le service le recoit.
const (
	DossierIndesirables = 1 // le message etait au courrier indesirable
	DossierAutre        = 2
)

var (
	// ErrIdentifiants : le service refuse l'identifiant ou le mot de passe.
	ErrIdentifiants = errors.New("identifiants refuses par Signal Spam")
	// ErrSaisie : identifiant ou mot de passe inutilisable (vide, ou
	// caractere que l'authentification ne sait pas porter).
	ErrSaisie = errors.New("identifiant ou mot de passe Signal Spam invalide")
	// ErrTropGros : le message depasse TailleMax.
	ErrTropGros = errors.New("message trop volumineux pour Signal Spam")
	// ErrVide : rien a signaler.
	ErrVide = errors.New("message vide")
)

// ErreurReponse : le service a repondu, mais pas ce qui etait attendu.
type ErreurReponse struct{ Code int }

func (e *ErreurReponse) Error() string {
	return "reponse inattendue de Signal Spam : " + strconv.Itoa(e.Code)
}

// ErreurReseau : le service n'a pas pu etre joint.
type ErreurReseau struct{ err error }

func (e *ErreurReseau) Error() string { return "Signal Spam injoignable : " + e.err.Error() }
func (e *ErreurReseau) Unwrap() error { return e.err }

// Client du service.
type Client struct {
	adresse string
	http    *http.Client
	agent   string
}

// jamaisDeRedirection : la reponse de redirection est rendue telle quelle.
func jamaisDeRedirection(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// Nouveau rend le client du service. version : celle de l'application,
// annoncee au service.
func Nouveau(version string) *Client {
	return &Client{adresse: Adresse, agent: agent(version), http: &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 90 * time.Second,
			ForceAttemptHTTP2:     true,
		},
		CheckRedirect: jamaisDeRedirection,
	}}
}

// PourTests rend un client qui parle a un faux service (adresse), par le
// client HTTP donne. Jamais appele par l'application.
func PourTests(adresse string, h *http.Client) *Client {
	copie := *h
	copie.CheckRedirect = jamaisDeRedirection
	return &Client{adresse: adresse, agent: agent("test"), http: &copie}
}

func agent(version string) string {
	if version == "" {
		version = "dev"
	}
	return "Purgatorius/" + version
}

// Valider dit si l'identifiant et le mot de passe peuvent etre envoyes au
// service (ErrSaisie sinon). L'authentification HTTP ne sait pas porter un
// identifiant qui contient « : », ni des caracteres de controle.
func Valider(identifiant, motDePasse string) error {
	if identifiant == "" || motDePasse == "" || len(identifiant) > 320 || len(motDePasse) > 1024 || strings.Contains(identifiant, ":") {
		return ErrSaisie
	}
	for _, s := range []string{identifiant, motDePasse} {
		for _, r := range s {
			if r < 0x20 || r == 0x7f {
				return ErrSaisie
			}
		}
	}
	return nil
}

// requete envoie une requete authentifiee au service et rend le code de sa
// reponse. Le corps de la reponse n'est pas garde.
func (c *Client) requete(ctx context.Context, methode, identifiant, motDePasse, corps string) (int, error) {
	var lecteur io.Reader
	if corps != "" {
		lecteur = strings.NewReader(corps)
	}
	req, err := http.NewRequestWithContext(ctx, methode, c.adresse, lecteur)
	if err != nil {
		return 0, err
	}
	req.SetBasicAuth(identifiant, motDePasse)
	req.Header.Set("User-Agent", c.agent)
	req.Header.Set("X-User-Agent", c.agent)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Accept", "*/*")
	if corps != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rep, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		// L'erreur de net/http nomme la methode et l'adresse (fixe), jamais
		// les en-tetes ni le corps.
		return 0, &ErreurReseau{err: err}
	}
	defer rep.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(rep.Body, 64<<10))
	return rep.StatusCode, nil
}

// Signaler envoie le message brut (tel que la boite le garde) au service.
// dossier : DossierIndesirables si le message etait au courrier indesirable,
// DossierAutre sinon. nil : le service a accepte le signalement (202).
func (c *Client) Signaler(ctx context.Context, identifiant, motDePasse string, brut []byte, dossier int) error {
	if err := Valider(identifiant, motDePasse); err != nil {
		return err
	}
	if len(brut) == 0 {
		return ErrVide
	}
	if len(brut) > TailleMax {
		return ErrTropGros
	}
	if dossier != DossierIndesirables {
		dossier = DossierAutre
	}
	// Formulaire standard : le message en base64, puis encode pour l'URL
	// (« + », « / » et « = » compris), pour arriver tel quel.
	corps := url.Values{"dossier": {strconv.Itoa(dossier)}, "message": {base64.StdEncoding.EncodeToString(brut)}}.Encode()
	code, err := c.requete(ctx, http.MethodPost, identifiant, motDePasse, corps)
	if err != nil {
		return err
	}
	switch code {
	case http.StatusAccepted:
		return nil
	case http.StatusUnauthorized:
		return ErrIdentifiants
	}
	return &ErreurReponse{Code: code}
}

// Verifier presente l'identifiant et le mot de passe au service, sans rien
// signaler (requete OPTIONS, comme le font ses modules). nil : acceptes.
func (c *Client) Verifier(ctx context.Context, identifiant, motDePasse string) error {
	if err := Valider(identifiant, motDePasse); err != nil {
		return err
	}
	code, err := c.requete(ctx, http.MethodOptions, identifiant, motDePasse, "")
	if err != nil {
		return err
	}
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusUnauthorized:
		return ErrIdentifiants
	}
	return &ErreurReponse{Code: code}
}

// String : jamais l'adresse d'un faux service dans un journal.
func (c *Client) String() string { return fmt.Sprintf("signalspam(%s)", c.agent) }
