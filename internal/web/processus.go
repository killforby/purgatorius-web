package web

// Un moteur par personne, chacun dans son propre processus (le meme binaire,
// lance avec un argument qui en fait un moteur) et dans son propre dossier
// de donnees. Le serveur et chaque moteur se parlent par deux tubes : une
// ligne JSON par appel dans un sens, une ligne JSON par reponse ou par
// evenement dans l'autre. Rien d'une personne ne passe par le moteur d'une
// autre : ni ses comptes, ni ses mots de passe, ni ses evenements.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"sync"
	"time"
)

// delaiArretMoteur : temps laisse a un moteur pour s'arreter de lui-meme (il
// ferme ses caches) avant d'etre tue. Variable pour les seuls tests.
var delaiArretMoteur = 7 * time.Second

const (
	// relancesMax relances d'un moteur par fenetreRelances : au-dela, il est
	// tenu pour indisponible jusqu'a la fin de la fenetre.
	relancesMax     = 5
	fenetreRelances = time.Minute
)

// ligneAppel : du serveur vers le moteur.
type ligneAppel struct {
	I uint64            `json:"i"`
	M string            `json:"m"`
	A []json.RawMessage `json:"a"`
}

// ligneMoteur : du moteur vers le serveur. Reponse a l'appel I (R : son
// resultat ; E : l'erreur rendue par la methode ; X : appel mal forme), ou
// evenement N de donnees D, ou annonce du demarrage (Pret).
type ligneMoteur struct {
	I    uint64          `json:"i,omitempty"`
	R    json.RawMessage `json:"r,omitempty"`
	E    *string         `json:"e,omitempty"`
	X    *refusMoteur    `json:"x,omitempty"`
	N    string          `json:"n,omitempty"`
	D    json.RawMessage `json:"d,omitempty"`
	Pret bool            `json:"pret,omitempty"`
}

type refusMoteur struct {
	S int    `json:"s"`
	T string `json:"t"`
}

// --- cote moteur ---------------------------------------------------------------

// ServirMoteur fait tourner un moteur pour le serveur qui l'a lance. Il lit
// les appels sur appels, y repond sur reponses et y pousse les evenements.
// demarrer recoit de quoi emettre les evenements et rend le moteur, celles de
// ses methodes qui sont joignables, et de quoi l'arreter. ServirMoteur rend
// la main quand appels se ferme : le serveur s'arrete, ou arrete ce moteur.
func ServirMoteur(appels io.Reader, reponses io.Writer, demarrer func(emettre func(nom string, donnees any)) (cible any, methodes []string, arreter func())) error {
	var ecriture sync.Mutex
	ecrire := func(l ligneMoteur) {
		brut, err := json.Marshal(l)
		if err != nil {
			log.Printf("moteur : ligne non envoyee (%v)", err)
			return
		}
		ecriture.Lock()
		defer ecriture.Unlock()
		_, _ = reponses.Write(append(brut, '\n'))
	}
	emettre := func(nom string, donnees any) {
		brut, err := json.Marshal(donnees)
		if err != nil {
			log.Printf("moteur : evenement %s non envoye (%v)", nom, err)
			return
		}
		ecrire(ligneMoteur{N: nom, D: brut})
	}
	cible, methodes, arreter := demarrer(emettre)
	defer arreter()
	l, err := lier(cible, methodes)
	if err != nil {
		return err
	}
	ecrire(ligneMoteur{Pret: true})
	lecture := bufio.NewReaderSize(appels, 64<<10)
	for {
		ligne, err := lecture.ReadBytes('\n')
		if len(bytes.TrimSpace(ligne)) > 0 {
			var a ligneAppel
			if json.Unmarshal(ligne, &a) != nil || a.I == 0 {
				log.Printf("moteur : appel illisible ignore")
			} else {
				// Un appel peut durer (synchro, corbeille) : chacun dans sa
				// goroutine, comme le fait la fenetre de l'application.
				go func() {
					resultat, erreurMoteur, err := l.appeler(a.M, a.A)
					var mal *erreurAppel
					switch {
					case errors.As(err, &mal):
						ecrire(ligneMoteur{I: a.I, X: &refusMoteur{mal.statut, mal.message}})
					case erreurMoteur != nil:
						texte := erreurMoteur.Error()
						ecrire(ligneMoteur{I: a.I, E: &texte})
					default:
						brut, err := json.Marshal(resultat)
						if err != nil {
							ecrire(ligneMoteur{I: a.I, X: &refusMoteur{500, "resultat illisible"}})
							return
						}
						ecrire(ligneMoteur{I: a.I, R: brut})
					}
				}()
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// --- cote serveur --------------------------------------------------------------

// OptionsProcessus : comment lancer le moteur d'une personne.
type OptionsProcessus struct {
	// Executable et Arguments : la commande qui fait tourner un moteur.
	Executable string
	Arguments  []string
	// Environnement rend l'environnement du moteur de la personne (son
	// dossier de donnees y figure). Erreur : pas de moteur pour elle.
	Environnement func(id string) ([]string, error)
	// Effacer efface les donnees de la personne, moteur arrete.
	Effacer func(id string) error
	// Journal recoit ce que les moteurs ecrivent sur leur sortie d'erreur.
	Journal io.Writer
	// Maintenant : l'horloge (remplacee dans les tests).
	Maintenant func() time.Time
}

// Processus lance, relance et arrete les moteurs. Il met en oeuvre Moteurs.
type Processus struct {
	opt     OptionsProcessus
	mu      sync.Mutex
	moteurs map[string]*moteurProcessus
	ferme   bool
	journal sync.Mutex // une ligne de journal a la fois
}

// NouveauxProcessus prepare le lanceur ; aucun moteur n'est encore lance.
func NouveauxProcessus(opt OptionsProcessus) (*Processus, error) {
	if opt.Executable == "" || opt.Environnement == nil || opt.Effacer == nil {
		return nil, errors.New("web : options des moteurs incompletes")
	}
	if opt.Journal == nil {
		opt.Journal = os.Stderr
	}
	if opt.Maintenant == nil {
		opt.Maintenant = time.Now
	}
	return &Processus{opt: opt, moteurs: map[string]*moteurProcessus{}}, nil
}

// Moteur rend le moteur de la personne, lance s'il ne tourne pas.
func (p *Processus) Moteur(id string) (Moteur, error) {
	p.mu.Lock()
	if p.ferme {
		p.mu.Unlock()
		return nil, ErrMoteurIndisponible
	}
	m := p.moteurs[id]
	if m == nil {
		m = &moteurProcessus{id: id, p: p}
		p.moteurs[id] = m
	}
	p.mu.Unlock()
	if err := m.assurer(true); err != nil {
		return nil, err
	}
	return m, nil
}

// Arreter arrete le moteur de la personne, s'il tourne.
func (p *Processus) Arreter(id string) {
	p.mu.Lock()
	m := p.moteurs[id]
	p.mu.Unlock()
	if m != nil {
		m.arreter()
	}
}

// Supprimer arrete le moteur de la personne puis efface ses donnees.
func (p *Processus) Supprimer(id string) error {
	p.mu.Lock()
	m := p.moteurs[id]
	delete(p.moteurs, id)
	p.mu.Unlock()
	if m != nil {
		m.arreter()
	}
	return p.opt.Effacer(id)
}

// Fermer arrete tous les moteurs (arret du serveur) et n'en lance plus.
func (p *Processus) Fermer() {
	p.mu.Lock()
	p.ferme = true
	tous := make([]*moteurProcessus, 0, len(p.moteurs))
	for _, m := range p.moteurs {
		tous = append(tous, m)
	}
	p.mu.Unlock()
	var attente sync.WaitGroup
	for _, m := range tous {
		attente.Add(1)
		go func() { defer attente.Done(); m.arreter() }()
	}
	attente.Wait()
}

// reponseMoteur : l'issue d'un appel, telle que le moteur l'a envoyee.
type reponseMoteur struct {
	resultat json.RawMessage
	erreur   *string
	refus    *refusMoteur
}

// moteurProcessus : le moteur d'une personne et le processus qui le porte.
type moteurProcessus struct {
	id string
	p  *Processus

	mu sync.Mutex
	// En marche : cmd, appels, enAttente, diffuseur et fini sont renseignes.
	cmd       *exec.Cmd
	appels    io.WriteCloser
	enAttente map[uint64]chan reponseMoteur
	suivant   uint64
	diffuseur *Diffuseur
	fini      chan struct{}
	// lancements : dates des derniers lancements (frein aux relances).
	lancements []time.Time
	ecriture   sync.Mutex
}

// assurer lance le moteur s'il ne tourne pas.
func (m *moteurProcessus) assurer(relancer bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd != nil {
		return nil
	}
	if !relancer {
		return ErrMoteurIndisponible
	}
	n := m.p.opt.Maintenant()
	recents := m.lancements[:0]
	for _, t := range m.lancements {
		if n.Sub(t) < fenetreRelances {
			recents = append(recents, t)
		}
	}
	m.lancements = recents
	if len(m.lancements) >= relancesMax {
		return fmt.Errorf("%w : trop de relances", ErrMoteurIndisponible)
	}
	env, err := m.p.opt.Environnement(m.id)
	if err != nil {
		return fmt.Errorf("%w : %v", ErrMoteurIndisponible, err)
	}
	// Deux tubes : le moteur lit ses appels sur le descripteur 3 et ecrit
	// ses reponses sur le 4 ; ses sorties habituelles restent au journal.
	lectureAppels, ecritureAppels, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("%w : %v", ErrMoteurIndisponible, err)
	}
	lectureReponses, ecritureReponses, err := os.Pipe()
	if err != nil {
		lectureAppels.Close()
		ecritureAppels.Close()
		return fmt.Errorf("%w : %v", ErrMoteurIndisponible, err)
	}
	cmd := exec.Command(m.p.opt.Executable, m.p.opt.Arguments...)
	cmd.Env = env
	cmd.ExtraFiles = []*os.File{lectureAppels, ecritureReponses}
	sortie := &journalMoteur{p: m.p, etiquette: "[" + m.id + "] "}
	cmd.Stdout, cmd.Stderr = sortie, sortie
	err = cmd.Start()
	lectureAppels.Close()
	ecritureReponses.Close()
	if err != nil {
		ecritureAppels.Close()
		lectureReponses.Close()
		m.lancements = append(m.lancements, n)
		log.Printf("web : moteur %s non lance (%v)", m.id, err)
		return fmt.Errorf("%w : %v", ErrMoteurIndisponible, err)
	}
	m.lancements = append(m.lancements, n)
	m.cmd, m.appels = cmd, ecritureAppels
	m.enAttente = map[uint64]chan reponseMoteur{}
	m.diffuseur = NouveauDiffuseur()
	m.fini = make(chan struct{})
	log.Printf("web : moteur %s lance", m.id)
	go m.lire(cmd, lectureReponses, m.enAttente, m.diffuseur, m.fini)
	return nil
}

// lire recoit ce que le moteur envoie, jusqu'a sa fin.
func (m *moteurProcessus) lire(cmd *exec.Cmd, reponses *os.File, enAttente map[uint64]chan reponseMoteur, d *Diffuseur, fini chan struct{}) {
	lecture := bufio.NewReaderSize(reponses, 64<<10)
	for {
		ligne, err := lecture.ReadBytes('\n')
		if len(bytes.TrimSpace(ligne)) > 0 {
			var l ligneMoteur
			switch {
			case json.Unmarshal(ligne, &l) != nil:
				log.Printf("web : ligne illisible du moteur %s", m.id)
			case l.N != "":
				d.Publier(l.N, l.D)
			case l.I != 0:
				m.mu.Lock()
				ch := enAttente[l.I]
				delete(enAttente, l.I)
				m.mu.Unlock()
				if ch != nil {
					ch <- reponseMoteur{l.R, l.E, l.X}
				}
			}
		}
		if err != nil {
			break
		}
	}
	reponses.Close()
	// Le moteur est fini : les appels en attente echouent, les pages
	// ouvertes sont prevenues, et le prochain appel le relancera.
	m.mu.Lock()
	if m.cmd == cmd {
		m.cmd, m.enAttente, m.diffuseur = nil, nil, nil
		if m.appels != nil {
			m.appels.Close()
			m.appels = nil
		}
	}
	for i, ch := range enAttente {
		close(ch)
		delete(enAttente, i)
	}
	m.mu.Unlock()
	d.Fermer()
	err := cmd.Wait()
	log.Printf("web : moteur %s arrete (%v)", m.id, err)
	close(fini)
}

// Evenements : le diffuseur du moteur en marche. Moteur arrete : un diffuseur
// deja ferme, pour que la page revienne demander ou elle en est.
func (m *moteurProcessus) Evenements() *Diffuseur {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.diffuseur != nil {
		return m.diffuseur
	}
	d := NouveauDiffuseur()
	d.Fermer()
	return d
}

// Appeler envoie l'appel au moteur et attend sa reponse.
func (m *moteurProcessus) Appeler(methode string, args []json.RawMessage) (json.RawMessage, error, error) {
	m.mu.Lock()
	if m.cmd == nil {
		m.mu.Unlock()
		return nil, nil, ErrMoteurIndisponible
	}
	m.suivant++
	i := m.suivant
	ch := make(chan reponseMoteur, 1)
	enAttente, appels := m.enAttente, m.appels
	enAttente[i] = ch
	m.mu.Unlock()
	if args == nil {
		args = []json.RawMessage{}
	}
	brut, err := json.Marshal(ligneAppel{I: i, M: methode, A: args})
	if err == nil {
		m.ecriture.Lock()
		_, err = appels.Write(append(brut, '\n'))
		m.ecriture.Unlock()
	}
	if err != nil {
		m.mu.Lock()
		delete(enAttente, i)
		m.mu.Unlock()
		return nil, nil, ErrMoteurIndisponible
	}
	rep, ok := <-ch
	switch {
	case !ok:
		return nil, nil, ErrMoteurIndisponible
	case rep.refus != nil:
		return nil, nil, &erreurAppel{rep.refus.S, rep.refus.T}
	case rep.erreur != nil:
		return nil, errors.New(*rep.erreur), nil
	case len(rep.resultat) == 0:
		return json.RawMessage("null"), nil, nil
	}
	return rep.resultat, nil, nil
}

// arreter demande au moteur de s'arreter (fin de ses appels), l'attend, et
// le tue s'il tarde.
func (m *moteurProcessus) arreter() {
	m.mu.Lock()
	cmd, fini := m.cmd, m.fini
	if cmd == nil {
		m.mu.Unlock()
		return
	}
	if m.appels != nil {
		m.appels.Close()
		m.appels = nil
	}
	m.mu.Unlock()
	select {
	case <-fini:
	case <-time.After(delaiArretMoteur):
		log.Printf("web : moteur %s trop long a s'arreter, tue", m.id)
		_ = cmd.Process.Kill()
		<-fini
	}
}

// journalMoteur recopie au journal ce qu'un moteur ecrit, ligne par ligne,
// en disant de quel moteur elle vient.
type journalMoteur struct {
	p         *Processus
	etiquette string
	reste     []byte
}

func (j *journalMoteur) Write(b []byte) (int, error) {
	j.reste = append(j.reste, b...)
	for {
		i := bytes.IndexByte(j.reste, '\n')
		if i < 0 {
			break
		}
		ligne := append([]byte(j.etiquette), j.reste[:i+1]...)
		j.p.journal.Lock()
		_, _ = j.p.opt.Journal.Write(ligne)
		j.p.journal.Unlock()
		j.reste = j.reste[i+1:]
	}
	return len(b), nil
}
