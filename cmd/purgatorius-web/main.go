// purgatorius-web : Purgatorius servi a un navigateur, sans fenetre ni bureau
// a distance. Le moteur est celui de la version bureau ; l'interface est la
// meme, chargee par le navigateur.
//
// Le serveur ne contient pas de moteur : pour chaque personne (celle des
// variables ci-dessous, l'administrateur, et celles qu'il cree), il lance ce
// meme binaire en moteur (« -moteur »), dans un processus et un dossier de
// donnees a part.
//
// Variables d'environnement :
//
//	PURGATORIUS_USER, PURGATORIUS_PASSWORD  identifiant et mot de passe de
//	                                        l'administrateur (obligatoires)
//	PURGATORIUS_PORT                        port d'ecoute (8443 par defaut)
//
// Le serveur n'ecoute qu'en HTTPS. Sans certificat, il s'en fabrique un au
// premier demarrage (auto-signe, garde avec les donnees). « -sante »
// interroge le serveur de la machine et sort 0 s'il repond (HEALTHCHECK).
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // les fuseaux horaires, meme dans une image qui n'en a pas

	"github.com/louis49/purgatorius/frontend"
	"github.com/louis49/purgatorius/internal/app"
	"github.com/louis49/purgatorius/internal/store"
	"github.com/louis49/purgatorius/internal/web"
)

// version : fixee a la compilation (-ldflags "-X main.version=...").
var version = ""

const portParDefaut = 8443

func port() (int, error) {
	v := strings.TrimSpace(os.Getenv("PURGATORIUS_PORT"))
	if v == "" {
		return portParDefaut, nil
	}
	p, err := strconv.Atoi(v)
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("PURGATORIUS_PORT invalide : %q", v)
	}
	return p, nil
}

// dossierWeb : ou le serveur garde son certificat et ses sessions.
func dossierWeb() (string, error) {
	d, err := store.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "web"), nil
}

// nomsLocaux : noms et adresses sous lesquels la machine est joignable, pour
// le certificat.
func nomsLocaux() []string {
	var noms []string
	if h, err := os.Hostname(); err == nil {
		noms = append(noms, h)
	}
	if adresses, err := net.InterfaceAddrs(); err == nil {
		for _, a := range adresses {
			if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() {
				noms = append(noms, ipn.IP.String())
			}
		}
	}
	return noms
}

// journalServeur : les erreurs de net/http, sans le bruit des poignees de
// main TLS ratees (un navigateur qui n'a pas encore accepte le certificat, un
// balayage du reseau).
type journalServeur struct{}

func (journalServeur) Write(p []byte) (int, error) {
	if !strings.Contains(string(p), "TLS handshake error") {
		log.Print("web : ", strings.TrimSpace(string(p)))
	}
	return len(p), nil
}

// sante interroge le serveur de la machine, en verifiant son certificat.
func sante() int {
	p, err := port()
	if err != nil {
		return 1
	}
	dossier, err := dossierWeb()
	if err != nil {
		return 1
	}
	pem, err := os.ReadFile(filepath.Join(dossier, "certificat.pem"))
	if err != nil {
		return 1
	}
	racines := x509.NewCertPool()
	if !racines.AppendCertsFromPEM(pem) {
		return 1
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: racines, ServerName: "localhost", MinVersion: tls.VersionTLS12}}}
	rep, err := client.Get("https://127.0.0.1:" + strconv.Itoa(p) + "/api/sante")
	if err != nil {
		return 1
	}
	defer rep.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(rep.Body, 1024))
	if rep.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

// argMoteur : lance avec cet argument, le binaire n'est pas le serveur mais
// le moteur d'une personne, que le serveur pilote (voir web.ServirMoteur).
const argMoteur = "-moteur"

// envDonnees : le dossier de donnees que le serveur attend de ce moteur. Le
// moteur refuse de demarrer s'il s'appreterait a en utiliser un autre (sur un
// systeme ou XDG_DATA_HOME ne decide pas du dossier, tous les moteurs
// partageraient celui de l'administrateur).
const envDonnees = "PURGATORIUS_DONNEES"

// dossierUtilisateur : le dossier d'une personne autre que l'administrateur,
// sous celui du serveur. id sert de nom de dossier : rien d'autre que la
// forme tiree par le registre n'est accepte.
func dossierUtilisateur(racine, id string) (string, error) {
	if !web.IDValide(id) {
		return "", fmt.Errorf("identifiant interne invalide")
	}
	return filepath.Join(racine, "utilisateurs", id), nil
}

// environnementMoteur rend l'environnement du moteur de chaque personne. Le
// moteur de l'administrateur garde le dossier de donnees du serveur ; celui
// de toute autre personne recoit le sien. Aucun ne recoit l'identifiant ni
// le mot de passe de l'administrateur.
func environnementMoteur(racine string) func(id string) ([]string, error) {
	return func(id string) ([]string, error) {
		donnees := racine
		if id != web.IDAdmin {
			d, err := dossierUtilisateur(racine, id)
			if err != nil {
				return nil, err
			}
			if err := os.MkdirAll(d, 0o700); err != nil {
				return nil, err
			}
			donnees = filepath.Join(d, "purgatorius")
		}
		var env []string
		for _, v := range os.Environ() {
			switch nom, _, _ := strings.Cut(v, "="); {
			case nom == "PURGATORIUS_USER" || nom == "PURGATORIUS_PASSWORD" || nom == envDonnees:
			case id != web.IDAdmin && (nom == "XDG_DATA_HOME" || nom == "DBUS_SESSION_BUS_ADDRESS"):
				// Ni le dossier de l'administrateur, ni un coffre du systeme
				// qui serait commun a tous : ses secrets vont dans son dossier.
			default:
				env = append(env, v)
			}
		}
		if id != web.IDAdmin {
			env = append(env, "XDG_DATA_HOME="+filepath.Dir(donnees))
		}
		return append(env, envDonnees+"="+donnees), nil
	}
}

// effacerDonnees efface le dossier d'une personne retiree. Jamais celui de
// l'administrateur.
func effacerDonnees(racine string) func(id string) error {
	return func(id string) error {
		d, err := dossierUtilisateur(racine, id)
		if err != nil {
			return err
		}
		return os.RemoveAll(d)
	}
}

// moteur : le binaire en moteur d'une personne. Il lit ses appels sur le
// descripteur 3, repond sur le 4, et s'arrete quand le serveur ferme le 3.
func moteur() error {
	appels, reponses := os.NewFile(3, "appels"), os.NewFile(4, "reponses")
	if appels == nil || reponses == nil {
		return errors.New("moteur lance hors du serveur")
	}
	if _, err := appels.Stat(); err != nil {
		return errors.New("moteur lance hors du serveur")
	}
	if _, err := reponses.Stat(); err != nil {
		return errors.New("moteur lance hors du serveur")
	}
	if attendu := os.Getenv(envDonnees); attendu != "" {
		if d, err := store.Dir(); err != nil || filepath.Clean(d) != filepath.Clean(attendu) {
			return fmt.Errorf("dossier de donnees inattendu : ce systeme ne permet pas un dossier par personne")
		}
	}
	// L'arret vient du serveur (fin des appels), pas des signaux : ceux d'un
	// terminal touchent tout le groupe, et le moteur doit fermer ses caches.
	signal.Ignore(os.Interrupt, syscall.SIGTERM)
	return web.ServirMoteur(appels, reponses, func(emettre func(string, any)) (any, []string, func()) {
		a, arreter := app.DemarrerSansFenetre(context.Background(), version, emettre)
		return a, app.MethodesInterface, arreter
	})
}

func lancer() error {
	utilisateur, motDePasse := os.Getenv("PURGATORIUS_USER"), os.Getenv("PURGATORIUS_PASSWORD")
	// Jamais de serveur sans mot de passe, ni de mot de passe par defaut.
	if err := web.ValiderIdentifiants(utilisateur, motDePasse); err != nil {
		return fmt.Errorf("%w : renseignez PURGATORIUS_USER et PURGATORIUS_PASSWORD", err)
	}
	p, err := port()
	if err != nil {
		return err
	}
	interfaceWeb, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		return err
	}
	racine, err := store.Dir()
	if err == nil {
		err = inscriptible(racine)
	}
	if err != nil {
		return fmt.Errorf("dossier de donnees : %w", conseilDroits(err))
	}
	dossier := filepath.Join(racine, "web")
	binaire, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, arret := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer arret()
	log.Printf("Purgatorius %s (serveur web)", versionAffichee())

	// Un moteur par personne, chacun dans son processus et son dossier.
	moteurs, err := web.NouveauxProcessus(web.OptionsProcessus{
		Executable: binaire, Arguments: []string{argMoteur},
		Environnement: environnementMoteur(racine), Effacer: effacerDonnees(racine),
	})
	if err != nil {
		return err
	}
	defer moteurs.Fermer()
	serveur, err := web.Nouveau(web.Options{
		Utilisateur: utilisateur, MotDePasse: motDePasse, Moteurs: moteurs, Interface: interfaceWeb, Dossier: dossier,
	})
	if err != nil {
		return err
	}
	certificat, err := web.Certificat(dossier, nomsLocaux(), time.Now())
	if err != nil {
		return fmt.Errorf("certificat : %w", err)
	}
	h := &http.Server{
		Addr:      ":" + strconv.Itoa(p),
		Handler:   serveur,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificat}, MinVersion: tls.VersionTLS12},
		// Pas de delai d'ensemble en lecture ni en ecriture : un flux
		// d'evenements reste ouvert, un appel au moteur peut durer. Le
		// serveur borne lui-meme la lecture des corps et l'ecriture des flux.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          log.New(journalServeur{}, "", 0),
	}
	fini := make(chan error, 1)
	go func() { fini <- h.ListenAndServeTLS("", "") }()
	log.Printf("web : a l'ecoute en HTTPS sur le port %d", p)
	go serveur.DemarrerMoteurs()
	select {
	case err := <-fini:
		return err
	case <-ctx.Done():
	}
	log.Printf("web : arret demande")
	// Docker accorde dix secondes a un conteneur qu'il arrete. Les moteurs
	// d'abord : chacun interrompt ses synchros et ferme ses caches (les
	// appels en cours rendent alors la main), puis le serveur.
	serveur.Fermer()
	moteurs.Fermer()
	fin, annuler := context.WithTimeout(context.Background(), 2*time.Second)
	defer annuler()
	if err := h.Shutdown(fin); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

// inscriptible : le serveur peut-il ecrire dans son dossier de donnees ? Un
// fichier d'essai y est cree puis retire. Sans ce controle, un dossier monte
// avec les droits d'un autre compte ne se voit que plus tard, a la premiere
// ecriture, par une erreur qui ne dit pas d'ou elle vient.
func inscriptible(dossier string) error {
	f, err := os.CreateTemp(dossier, ".essai-*")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}

// conseilDroits : a une erreur de droits sur le dossier de donnees, ajoute le
// compte sous lequel le serveur tourne et ce qu'il faut faire depuis l'hote.
func conseilDroits(err error) error {
	if !errors.Is(err, fs.ErrPermission) {
		return err
	}
	return fmt.Errorf("%w ; ce dossier (/config dans l'image Docker) doit appartenir au compte du serveur, ici %d:%d : depuis l'hote, chown -R %d:%d sur le dossier monte",
		err, os.Getuid(), os.Getgid(), os.Getuid(), os.Getgid())
}

func versionAffichee() string {
	if version == "" {
		return "dev"
	}
	return version
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-sante" {
		os.Exit(sante())
	}
	if len(os.Args) > 1 && os.Args[1] == argMoteur {
		if err := moteur(); err != nil {
			log.Printf("moteur : %v", err)
			os.Exit(1)
		}
		return
	}
	if err := lancer(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("demarrage impossible : %v", err)
		os.Exit(1)
	}
}
