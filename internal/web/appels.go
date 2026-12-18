package web

// Relais des appels de l'interface vers le moteur. Seules les methodes
// inscrites a la construction sont joignables ; les arguments arrivent en
// JSON et sont convertis vers les types que la methode attend, comme le fait
// la liaison de la version bureau.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"reflect"
	"runtime/debug"
)

// tailleMaxAppel borne le corps d'un appel (une longue liste de messages
// choisis tient largement dedans).
const tailleMaxAppel = 16 << 20

var typeErreur = reflect.TypeOf((*error)(nil)).Elem()

type liaisons struct {
	methodes map[string]reflect.Value
}

// lier prepare les methodes noms de cible. Erreur si l'une d'elles n'existe
// pas : la liste ne doit jamais promettre plus que le moteur n'offre.
func lier(cible any, noms []string) (*liaisons, error) {
	if cible == nil {
		return nil, errors.New("web : moteur absent")
	}
	l := &liaisons{methodes: make(map[string]reflect.Value, len(noms))}
	v := reflect.ValueOf(cible)
	for _, nom := range noms {
		m := v.MethodByName(nom)
		if !m.IsValid() {
			return nil, fmt.Errorf("web : methode %s absente du moteur", nom)
		}
		l.methodes[nom] = m
	}
	return l, nil
}

// erreurAppel : l'appel est mal forme (ce n'est pas une erreur du moteur).
type erreurAppel struct {
	statut  int
	message string
}

func (e *erreurAppel) Error() string { return e.message }

// appeler execute la methode. resultat et erreurMoteur : ce que la methode a
// rendu (l'erreur du moteur va telle quelle a l'interface). err : appel mal
// forme, methode inconnue, ou panique du moteur.
func (l *liaisons) appeler(methode string, args []json.RawMessage) (resultat any, erreurMoteur error, err error) {
	m, ok := l.methodes[methode]
	if !ok {
		return nil, nil, &erreurAppel{http.StatusNotFound, "methode inconnue"}
	}
	t := m.Type()
	if len(args) != t.NumIn() {
		return nil, nil, &erreurAppel{http.StatusBadRequest, fmt.Sprintf("%d arguments, %d attendus", len(args), t.NumIn())}
	}
	in := make([]reflect.Value, t.NumIn())
	for i := range in {
		v := reflect.New(t.In(i))
		if err := json.Unmarshal(args[i], v.Interface()); err != nil {
			return nil, nil, &erreurAppel{http.StatusBadRequest, fmt.Sprintf("argument %d illisible", i+1)}
		}
		in[i] = v.Elem()
	}
	defer func() {
		if p := recover(); p != nil {
			// Ni les arguments ni le resultat ne vont au journal.
			log.Printf("web : panique dans %s : %v\n%s", methode, p, debug.Stack())
			resultat, erreurMoteur, err = nil, nil, &erreurAppel{http.StatusInternalServerError, "erreur interne"}
		}
	}()
	for _, o := range m.Call(in) {
		if o.Type().Implements(typeErreur) {
			if !o.IsNil() {
				return nil, o.Interface().(error), nil
			}
			continue
		}
		resultat = o.Interface()
	}
	return resultat, nil, nil
}
