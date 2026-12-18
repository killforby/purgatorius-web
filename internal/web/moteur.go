package web

// Le moteur d'une personne, vu du serveur. Chaque personne a le sien : ses
// boites, ses mots de passe de messagerie, son cache, son historique et ses
// reglages ne sont joignables que par ses propres sessions.

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

// ErrMoteurIndisponible : le moteur de la personne ne repond pas (arrete, en
// cours de redemarrage, ou personne desactivee).
var ErrMoteurIndisponible = errors.New("moteur indisponible")

// Moteur : le moteur d'une personne.
type Moteur interface {
	// Appeler relaie un appel de l'interface. resultat : ce que la methode
	// a rendu, en JSON. erreurMoteur : l'erreur qu'elle a rendue, a montrer
	// telle quelle. err : appel mal forme (*erreurAppel) ou moteur
	// indisponible.
	Appeler(methode string, args []json.RawMessage) (resultat json.RawMessage, erreurMoteur error, err error)
	// Evenements : le diffuseur des evenements de ce moteur. Il change quand
	// le moteur redemarre (les pages se rechargent alors).
	Evenements() *Diffuseur
}

// Moteurs fournit le moteur de chaque personne, d'apres son identifiant
// interne (IDAdmin, ou celui du registre des utilisateurs).
type Moteurs interface {
	// Moteur rend le moteur de la personne, demarre au besoin.
	Moteur(id string) (Moteur, error)
	// Arreter arrete le moteur de la personne (desactivation) : il ne sera
	// relance que par un nouvel appel a Moteur.
	Arreter(id string)
	// Supprimer arrete le moteur de la personne et efface ses donnees.
	Supprimer(id string) error
}

// moteurLocal : un moteur dans le processus meme (processus du moteur, tests,
// banc d'essai).
type moteurLocal struct {
	liaisons  *liaisons
	diffuseur *Diffuseur
}

// NouveauMoteurLocal sert les methodes noms de cible. Erreur si l'une d'elles
// n'existe pas.
func NouveauMoteurLocal(cible any, noms []string, d *Diffuseur) (Moteur, error) {
	if d == nil {
		return nil, errors.New("web : diffuseur absent")
	}
	l, err := lier(cible, noms)
	if err != nil {
		return nil, err
	}
	return &moteurLocal{liaisons: l, diffuseur: d}, nil
}

func (m *moteurLocal) Evenements() *Diffuseur { return m.diffuseur }

func (m *moteurLocal) Appeler(methode string, args []json.RawMessage) (json.RawMessage, error, error) {
	resultat, erreurMoteur, err := m.liaisons.appeler(methode, args)
	if err != nil || erreurMoteur != nil {
		return nil, erreurMoteur, err
	}
	brut, err := json.Marshal(resultat)
	if err != nil {
		return nil, nil, &erreurAppel{500, "resultat illisible"}
	}
	return brut, nil, nil
}

// MoteursFixes : des moteurs donnes d'avance (tests, banc d'essai). Arreter
// et Supprimer ne font que retirer le moteur de la table.
type MoteursFixes struct {
	mu      sync.Mutex
	moteurs map[string]Moteur
}

// NouveauxMoteursFixes rend une table de moteurs, par identifiant interne.
func NouveauxMoteursFixes(moteurs map[string]Moteur) *MoteursFixes {
	m := &MoteursFixes{moteurs: map[string]Moteur{}}
	for id, x := range moteurs {
		m.moteurs[id] = x
	}
	return m
}

func (m *MoteursFixes) Moteur(id string) (Moteur, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if x, ok := m.moteurs[id]; ok {
		return x, nil
	}
	return nil, fmt.Errorf("%w : aucun moteur pour %s", ErrMoteurIndisponible, id)
}

func (m *MoteursFixes) Arreter(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if x, ok := m.moteurs[id]; ok {
		x.Evenements().Fermer()
	}
}

func (m *MoteursFixes) Supprimer(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if x, ok := m.moteurs[id]; ok {
		x.Evenements().Fermer()
		delete(m.moteurs, id)
	}
	return nil
}
